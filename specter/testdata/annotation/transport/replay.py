#!/usr/bin/env python3
"""Replay the AC-64/65 matrix. Every command and artifact fails closed."""
import argparse
import json
import os
import re
from pathlib import Path
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET

HERE = Path(__file__).resolve().parent
parser = argparse.ArgumentParser()
parser.add_argument('--output', type=Path, required=True, help='new writable output directory')
args = parser.parse_args()
out = args.output.resolve()
out.mkdir(parents=True, exist_ok=False)
repo = Path(os.environ.get('SPECTER_PROJECT', HERE.parents[2])).resolve()
cli = Path(os.environ.get('SPECTER', repo / 'bin/specter')).resolve()
jest = Path(os.environ.get('JEST_NODE_MODULES', HERE / 'js/jest-install/node_modules')).resolve()
vitest = Path(os.environ.get('VITEST_NODE_MODULES', HERE / 'js/vitest-install/node_modules')).resolve()
commands = []

def require(condition, context):
    if not condition:
        raise RuntimeError(f'replay check failed: {context}')

def run(label, command, cwd=out, env=None):
    process = subprocess.run([str(v) for v in command], cwd=cwd, env=env, capture_output=True, text=True)
    (out / (label + '.stdout')).write_text(process.stdout)
    (out / (label + '.stderr')).write_text(process.stderr)
    commands.append({'label': label, 'command': [str(v) for v in command], 'cwd': str(cwd), 'exit': process.returncode})
    (out / 'commands.json').write_text(json.dumps(commands, indent=2) + '\n')
    if process.returncode:
        raise RuntimeError(f'{label} exited {process.returncode}; see {out}')
    return process.stdout

require(run('node-version', ['node', '--version']).strip() == 'v24.14.1', 'Node version')
require(run('python-version', [sys.executable, '--version']).strip() == 'Python 3.12.3', 'Python version')
require(run('pytest-version', [sys.executable, '-m', 'pytest', '--version']).strip() == 'pytest 9.0.2', 'pytest version')
require('go1.27.3' in run('go-version', ['go', 'version'], cwd=repo), 'Go version')
for location, packages in [(jest, {'jest': '29.7.0', 'jest-junit': '17.0.0', 'ts-jest': '29.4.9', 'typescript': '5.9.3'}), (vitest, {'vitest': '4.1.12'})]:
    for name, version in packages.items():
        require(json.loads((location / name / 'package.json').read_text())['version'] == version, name)

for filename in ['fixture.test.js', 'fixture.test.ts']:
    shutil.copyfile(HERE / 'js' / filename, out / filename)
(out / 'node_modules').symlink_to(vitest, target_is_directory=True)
for label, capture, buffered, ts in [('jest-capture-false', False, False, False), ('jest-capture-true', True, False, False), ('jest-buffered', True, True, False), ('jest-ts', True, True, True)]:
    config = {'rootDir': str(out), 'testMatch': ['**/fixture.test.' + ('ts' if ts else 'js')], 'testEnvironment': 'node', 'reporters': [[str(jest / 'jest-junit'), {'outputDirectory': str(out), 'outputName': label + '.xml', 'includeConsoleOutput': str(capture).lower()}]]}
    if buffered:
        config['verbose'] = False
    if ts:
        config['transform'] = {r'^.+\.tsx?$': [str(jest / 'ts-jest'), {'diagnostics': False, 'tsconfig': {'target': 'ES2020', 'module': 'commonjs'}}]}
    path = out / (label + '.config.json')
    path.write_text(json.dumps(config, indent=2) + '\n')
    run(label, ['node', jest / 'jest/bin/jest.js', '--config', path, '--runInBand'])
for label, ext in [('vitest', 'js'), ('vitest-ts', 'ts')]:
    run(label, ['node', vitest / 'vitest/vitest.mjs', 'run', 'fixture.test.' + ext, '--globals', '--reporter=junit', '--outputFile=' + str(out / (label + '.xml')), '--maxWorkers=1'])

shutil.copyfile(HERE / 'python/test_transport.py', out / 'test_transport.py')
for mode in ['default', 'no', 'all', 'system-out', 'system-err', 'all-default-format']:
    cmd = [sys.executable, '-m', 'pytest', '-c', '/dev/null', '-q', out / 'test_transport.py', '--junitxml=' + str(out / (mode + '.xml')), '-o', 'junit_log_passing_tests=true']
    if mode != 'default':
        cmd += ['-o', 'junit_logging=' + ('all' if mode == 'all-default-format' else mode)]
    if mode != 'all-default-format':
        cmd += ['-o', 'log_format=%(message)s']
    run('pytest-' + mode, cmd)

# Public ingest entry points are exercised by a short-lived package inside the module.
# Test expectations remain in manifest.json; the probe returns observations only.
import tempfile
with tempfile.TemporaryDirectory(prefix='transport-probe-', dir=repo) as probe_dir:
    probe = Path(probe_dir) / 'main.go'
    probe.write_text('package main\nimport("encoding/json";"os";"github.com/Hanalyx/specter/internal/ingest")\nfunc main(){b,e:=os.ReadFile(os.Args[1]);if e!=nil{panic(e)};var r []ingest.TestResult;if len(os.Args)>2{r,e=ingest.ParseGoTest(b)}else{r,e=ingest.ParseJUnit(b)};if e!=nil{panic(e)};json.NewEncoder(os.Stdout).Encode(r)}\n')
    manifest = json.loads((HERE / 'manifest.json').read_text())
    for report in manifest['reports']:
        xmlpath = out / Path(report['path']).name
        require(xmlpath.stat().st_size > 0, 'nonempty report')
        tree = ET.parse(xmlpath)
        def portable(value):
            if value is None:
                return None
            # Only absolute installation/source paths vary; retain stack frames,
            # locations, channel bytes and the complete suite console JSON.
            value = re.sub(r'/[^\s()\"\\]*?/node_modules/', '/NODE_MODULES/', value)
            value = re.sub(r'/[^\s()\"\\]*?/(fixture\.test\.[jt]s|test_transport\.py)', r'/REPLAY/\1', value)
            return value

        suites = list(tree.iter('testsuite'))
        require(len(suites) == len(report['suites']), xmlpath)
        for suite, want in zip(suites, report['suites']):
            require(suite.get('name', '') == want['name'], (xmlpath, suite.attrib))
            for tag, key in [('system-out', 'system_out'), ('system-err', 'system_err')]:
                require(portable(suite.findtext(tag)) == portable(want[key]), (xmlpath, 'suite', tag))
        actual = list(tree.iter('testcase'))
        expected = report['cases']
        require(len(actual) == len(expected), xmlpath)
        for index, (case, want) in enumerate(zip(actual, expected)):
            require(case.get('name', '') == want['name'], (xmlpath, case.attrib))
            require(case.get('classname', '') == want['classname'], (xmlpath, case.attrib))
            for tag, key in [('system-out', 'system_out'), ('system-err', 'system_err')]:
                value = case.findtext(tag)
                target = want[key]
                # Source paths change in default pytest log prefixes. Preserve all other bytes.
                if value is not None:
                    value = value.replace(str(out), '/REPLAY')
                if target is not None:
                    target = target.replace('/tmp/runner-transport-python-go-measure', '/REPLAY')
                require(value == target, (xmlpath, want['name'], tag, value, target))
            # Isolate each emitted record, so a different record cannot mask a
            # dropped selection or an uncollapsed duplicate in normalized output.
            isolated = ET.Element('testsuite')
            isolated.append(case)
            casepath = out / (xmlpath.stem + f'-case-{index}.xml')
            ET.ElementTree(isolated).write(casepath, encoding='utf-8', xml_declaration=True)
            case_result = out / (casepath.stem + '.results.json')
            run(casepath.stem + '-ingest', [cli, 'ingest', '--junit', casepath, '--output', case_result])
            normalized_case = json.loads(case_result.read_text())
            actual_case_pairs = [(r['spec_id'], r['ac_id']) for r in normalized_case.get('results', [])]
            require(sorted(actual_case_pairs) == sorted(set(map(tuple, want['pairs']))), (casepath, actual_case_pairs, want['pairs']))
        observed = json.loads(run(xmlpath.stem + '-parser', ['go', 'run', probe, xmlpath], cwd=repo))
        require(isinstance(observed, (list, type(None))), 'parser result type')
        pairs = [[r['SpecID'], r['ACID']] for r in observed or []]
        expected_pairs = [pair for case in expected for pair in case['pairs']]
        require(pairs == expected_pairs, (xmlpath, pairs, expected_pairs))
        result = out / (xmlpath.stem + '.results.json')
        run(xmlpath.stem + '-ingest', [cli, 'ingest', '--junit', xmlpath, '--output', result])
        normalized = json.loads(result.read_text())
        got_pairs = sorted(set((r['spec_id'], r['ac_id']) for r in normalized.get('results', [])))
        require(got_pairs == sorted(set(map(tuple, expected_pairs))), (xmlpath, got_pairs))

    workspace = out / 'go'
    workspace.mkdir()
    for filename in ['go.mod', 'transport_test.go']:
        shutil.copyfile(HERE / 'go' / filename, workspace / filename)
    stream = run('go-runner', ['go', 'test', '-json', '-count=1', '.'], cwd=workspace)
    (workspace / 'go.jsonl').write_text(stream)
    run('go-ingest', [cli, 'ingest', '--go-test', workspace / 'go.jsonl', '--output', workspace / 'results.json'])
    results = json.loads((workspace / 'results.json').read_text())
    require(sorted(set((r['spec_id'], r['ac_id']) for r in results['results'])) == [('transport-spec', 'AC-01')], 'Go aggregate pairs')
    observed = json.loads(run('go-parser', ['go', 'run', probe, workspace / 'go.jsonl', 'go'], cwd=repo))
    expected_records = [('TestComplete', 'transport-spec', 'AC-01'), ('TestName/transport-spec/AC-01', 'transport-spec', 'AC-01')]
    require([(r['Name'], r['SpecID'], r['ACID']) for r in observed or []] == expected_records, ('go-parser', observed, expected_records))
    events = [json.loads(line) for line in stream.splitlines()]
    controls = {'TestComplete': [('transport-spec', 'AC-01')], 'TestName/transport-spec/AC-01': [('transport-spec', 'AC-01')], 'TestSplit': [], 'TestSplit/child': [], 'TestName': []}
    terminals = [event['Test'] for event in events if event.get('Test') and event['Action'] in ('pass', 'fail', 'skip')]
    require(sorted(terminals) == sorted(controls), ('go terminal records', terminals))
    for index, (name, expected_pairs) in enumerate(controls.items()):
        casepath = workspace / f'case-{index}.jsonl'
        casepath.write_text(''.join(json.dumps(event) + '\n' for event in events if event.get('Test') == name))
        resultpath = workspace / f'case-{index}.results.json'
        run(f'go-case-{index}-ingest', [cli, 'ingest', '--go-test', casepath, '--output', resultpath])
        selected = json.loads(resultpath.read_text())
        pairs = [(r['spec_id'], r['ac_id']) for r in selected.get('results', [])]
        require(pairs == expected_pairs, (name, pairs, expected_pairs))
print(f'All runner/parser/ingest checks passed; artifacts: {out}')
