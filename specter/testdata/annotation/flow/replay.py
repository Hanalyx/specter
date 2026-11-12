#!/usr/bin/env python3
"""Manual, offline replay of the pinned flow corpus; no installation performed."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET

HERE = Path(__file__).resolve().parent


def require(condition, description):
    if not condition:
        raise RuntimeError(description)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', required=True, type=Path)
    parser.add_argument('--specter', required=True, type=Path)
    parser.add_argument('--node-modules', required=True, type=Path)
    args = parser.parse_args()
    output = args.output.resolve()
    cli = args.specter.resolve()
    modules = args.node_modules.resolve()
    output.mkdir(parents=True, exist_ok=False)
    env = dict(os.environ, GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off',
               GOSUMDB='off', GOFLAGS='-buildvcs=false')
    commands = []

    def run(label, argv, cwd=output, expected=0):
        argv = [str(x) for x in argv]
        result = subprocess.run(argv, cwd=cwd, env=env, capture_output=True)
        (output / (label + '.stdout')).write_bytes(result.stdout)
        (output / (label + '.stderr')).write_bytes(result.stderr)
        commands.append(dict(label=label, argv=argv, cwd=str(cwd), exit=result.returncode))
        (output / 'commands.json').write_text(json.dumps(commands, indent=2) + '\n')
        require(result.returncode == expected, f'{label}: exit {result.returncode}, expected {expected}')
        return result.stdout

    versions = json.loads((HERE / 'versions.json').read_text())
    for label, argv in [('node', ['node', '--version']),
                        ('python', [sys.executable, '--version']),
                        ('pytest', [sys.executable, '-m', 'pytest', '--version']),
                        ('go', ['go', 'version'])]:
        require(run(label + '-version', argv).decode().strip() == versions[label], label + ' version differs')
    for name, version in json.loads((HERE / 'jest-package.json').read_text())['devDependencies'].items():
        require(json.loads((modules / name / 'package.json').read_text())['version'] == version,
                name + ' version differs')
    for case in json.loads((HERE / 'manifest.json').read_text())['cases']:
        name = case['name']
        directory = output / name
        shutil.copytree((HERE / case['source']).parent, directory)
        if case['format'] == 'go':
            (directory / (case['file'] + '.txt')).rename(directory / case['file'])
            argv = ['go', 'test', '-json', '-count=1']
            if case['vet_off']:
                argv.append('-vet=off')
            raw = run(name, argv, directory, case['runner_exit'])
            report = directory / 'runner.jsonl'
            report.write_bytes(raw)
            terminal = [json.loads(line) for line in raw.splitlines()]
            names = [event['Test'] for event in terminal
                     if event.get('Test') and event.get('Action') in ('pass', 'fail', 'skip')]
            require(sorted(names) == sorted(case['expected_names']), name + ': registered names')
            scanned = len(names)
            if 'default_vet_exit' in case:
                run(name + '-default-vet', ['go', 'test', '-json', '-count=1'], directory,
                    case['default_vet_exit'])
        else:
            report = directory / 'runner.xml'
            if case['file'].endswith('.ts'):
                config = json.loads((HERE / 'jest.config.json').read_text())
                config['rootDir'] = str(directory)
                config['reporters'][0][0] = str(modules / 'jest-junit')
                config['reporters'][0][1]['outputDirectory'] = str(directory)
                config['transform'][r'^.+\.tsx?$'][0] = str(modules / 'ts-jest')
                config_path = directory / 'jest.config.json'
                config_path.write_text(json.dumps(config, indent=2) + '\n')
                argv = ['node', modules / 'jest/bin/jest.js', '--config', config_path,
                        '--runInBand', '--no-cache']
            else:
                argv = [sys.executable, '-m', 'pytest', '-c', '/dev/null', '-q', case['file'],
                        '--junitxml=runner.xml', '-o', 'junit_family=xunit2', '-o',
                        'junit_logging=system-out', '-o', 'junit_log_passing_tests=true']
            run(name, argv, directory, case['runner_exit'])
            tree = ET.parse(report)
            tests = tree.findall('.//testcase')
            scanned = len(tests)
            actual_names = [(test.get('name', ''), test.get('classname', ''))
                            for test in tests]
            expected_names = [(test['name'], test['classname'])
                              for test in case['expected_xml_cases']]
            require(actual_names == expected_names, name + ': ordered testcase names/classnames')
            require([suite.get('name', '') for suite in tree.findall('.//testsuite')]
                    == [suite['name'] for suite in case['expected_xml_suites']],
                    name + ': ordered suite names')
            if case.get('testcase_output_absent'):
                require(all(t.find('system-out') is None and t.find('system-err') is None
                            for t in tests), name + ': testcase channels')
                suites = '\n'.join((t.text or '') for t in tree.findall('.//testsuite/system-out'))
                for marker in ('// @spec flow-spec', '// @ac AC-01'):
                    require((marker in suites) == case['suite_markers'],
                            name + ': suite marker presence: ' + marker)
        require(scanned == case['scanned'], name + ': scanned records')
        results = directory / 'results.json'
        run(name + '-ingest', [cli, 'ingest', '--go-test' if case['format'] == 'go' else '--junit',
                              report, '--output', results], directory)
        selected = json.loads(results.read_text())['results']
        pairs = [[entry['spec_id'], entry['ac_id']] for entry in selected]
        require(pairs == case['pairs'], name + ': selected pairs')
        require(scanned - len(selected) == case['dropped'], name + ': dropped records')
    print('Replayed all 75 fixtures; artifacts:', output)


if __name__ == '__main__':
    main()
