#!/usr/bin/env python3
"""Freeze current scanner behavior; no expected future grammar is selected."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
HERE = Path(__file__).resolve().parent
os.chdir(ROOT)

def run(args, **kwargs):
    return subprocess.run(args, check=True, text=True, capture_output=True, **kwargs).stdout

cases = json.loads((HERE / 'inputs.json').read_text())
# Same suffixes, skips and default exclusions as discoverTestFiles("") at baseline.
# Manifest has no tests_glob or custom exclude. Keep this explicit in the evidence.
def discover_test_files():
    paths = []
    for base, dirs, names in os.walk('.'):
        dirs[:] = sorted(d for d in dirs if d not in {'node_modules', 'dist', '.git', 'vendor', '__pycache__', '.next'})
        for name in sorted(names):
            if name.endswith(('.test.ts', '.test.js', '.test.py', '_test.go', '_test.py')):
                paths.append(str(Path(base) / name))
    return sorted(paths)
files = discover_test_files()
# Record the working-tree snapshot actually read, independently of HEAD.
measured_paths = set(files)
# go list supplies the repository Go compilation dependencies and embedded files.
deps = run(['go','list','-deps','-json','./testdata/annotation/measure.go'])
decoder = json.JSONDecoder()
while deps.strip():
    package, end = decoder.raw_decode(deps.lstrip())
    deps = deps.lstrip()[end:]
    directory = Path(package.get('Dir','/'))
    if directory.is_relative_to(ROOT) and directory != HERE:
        measured_paths.update(str((directory/name).relative_to(ROOT))
                              for key in ('GoFiles','CgoFiles','EmbedFiles')
                              for name in package.get(key,[]))
# These five existing specs govern S0; the later grammar draft does not.
measured_paths.update(f'specs/spec-{name}.spec.yaml' for name in ('coverage','check','ingest','manifest','vscode'))
# Discovery is mirrored, so identify the reference source as well as manifest.
measured_paths.update(('cmd/specter/main.go','cmd/specter/exclude_match.go',
                       'specter.yaml', 'go.mod', 'go.sum', 'testdata/annotation/inputs.json',
                       'testdata/annotation/measure.py','testdata/annotation/measure.go',
                       'vscode-extension/src/annotations.ts','vscode-extension/src/extension.ts',
                       'vscode-extension/package.json', 'vscode-extension/package-lock.json',
                       'vscode-extension/node_modules/typescript/package.json',
                       'vscode-extension/node_modules/typescript/lib/typescript.js'))
def source_hashes():
    return {p: hashlib.sha256(Path(p).read_bytes()).hexdigest() for p in sorted(measured_paths)}
hashes = source_hashes()
# Exclude generated JSON reports: no output hashes feed their own output.
dirty = run(['git', 'status', '--porcelain=v1', '--untracked-files=all', '--ignored=matching', '--', *sorted(measured_paths)]).splitlines()
provenance = {'measurement_context':'working-tree snapshot',
              'head_reference_commit':run(['git','rev-parse','HEAD']).strip(),
              'sha256':hashes, 'measured_paths_git_status':dirty,
              'measured_paths_dirty':bool(dirty),
              'tracked_measured_paths_dirty':subprocess.run(['git','diff','--quiet','HEAD','--',*sorted(measured_paths)]).returncode != 0}
payload = json.dumps({'Cases': cases, 'Files': files})
base = json.loads(run(['go', 'run', './testdata/annotation/measure.go'], input=payload))

# Apply a counterfactual through Go's overlay: production files remain untouched.
# Restrict the change to runtime reachability: drop bare body-pair reachability; require both
# marker substrings among statically recognized print-family literals.
with tempfile.TemporaryDirectory(prefix='specter-s0-') as scratch:
    replacements = {}
    for lang in ('go', 'ts', 'py'):
        p = ROOT / f'internal/checker/unreachable_{lang}.go'
        s = p.read_text()
        if lang == 'go':
            start = s.index('\t\t// Helper-wrapped subtest pattern')
            end = s.index('\t\t// Convention B', start)
            s = s[:start] + s[end:]
            s = s.replace('nonLiteralSubtest bool', 'nonLiteralSubtest bool\n sawSpec, sawAC bool')
            old = '''if acID != "" && callHasLiteralContaining(call, "@ac "+acID) {
				foundReachable = true
				return false
			}
			if specID != "" && callHasLiteralContaining(call, "@spec "+specID) {
				foundReachable = true
				return false
			}'''
            new = '''if acID != "" && callHasLiteralContaining(call, "@ac "+acID) { sawAC = true }
            if specID != "" && callHasLiteralContaining(call, "@spec "+specID) { sawSpec = true }
            if sawAC && sawSpec { foundReachable = true; return false }'''
            assert old in s
            s = s.replace(old, new)
        else:
            signature = ('func (e *tsTestEntry) reachesViaConsoleLog' if lang == 'ts' else 'func (d *pyTestDef) reachesViaPrint')
            a = s.index(signature)
            b = s.index('\n}\n', a) + 3
            f = s[a:b]
            f = f.replace(' bool {', ' bool {\n sawSpec, sawAC := false, false', 1)
            f = f.replace('return true', 'sawAC = true', 1).replace('return true', 'sawSpec = true', 1)
            f = f.replace('return false', 'return sawSpec && sawAC')
            s = s[:a] + f + s[b:]
        dest = Path(scratch) / p.name
        dest.write_text(s)
        replacements[str(p)] = str(dest)
    overlay = Path(scratch) / 'overlay.json'
    overlay.write_text(json.dumps({'Replace': replacements}))
    tightened = json.loads(run(['go', 'run', '-overlay', str(overlay), './testdata/annotation/measure.go'], input=payload))

def ordered(ds):
    return sorted(ds or [], key=lambda d: json.dumps(d, sort_keys=True))
for result in (base, tightened):
    result['dogfood'] = ordered(result['dogfood'])
    for c in result['cases']:
        c['checker_xref'] = ordered(c['checker_xref'])
        for key in ('reachability', 'reachability_without_runtime_control'):
            for lang in c[key]:
                c[key][lang] = ordered(c[key][lang])
        c['checker_known_spec_empty_acs'] = ordered(c['checker_known_spec_empty_acs'])
old = {json.dumps(d, sort_keys=True) for d in base['dogfood']}
added = [d for d in tightened['dogfood'] if json.dumps(d, sort_keys=True) not in old]

# Execute the actual pure extension helper and exact regex literals from the
# extension's provider functions (loading extension.ts itself requires VS Code).
node = r'''
const fs=require('fs'),ts=require('./vscode-extension/node_modules/typescript');
const input=JSON.parse(fs.readFileSync(0,'utf8'));
const source=fs.readFileSync('vscode-extension/src/annotations.ts','utf8');
const m={exports:{}};
new Function('module','exports',ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText)(m,m.exports);
const ext=fs.readFileSync('vscode-extension/src/extension.ts','utf8');
function expression(anchor){const start=ext.indexOf(anchor);if(start<0)throw Error(anchor);return ext.slice(start).split('\n')[0].match(/= (\/.*\/g?);/)[1];}
const hover=ext.match(/const m = line.match\((\/.*@ac.*\/)\);/)[1];
const spec=ext.match(/const specRefMatch = text.match\((\/.*\/)\);/)[1];
const ac=expression('const acPattern =');
process.stdout.write(JSON.stringify({literals:{hover,spec,ac},cases:input.map(c=>({id:c.ID,ts_wrapper_syntax:ts.createSourceFile('case.test.ts',c.Source+'\nit("'+(c.Title||'plain')+'", () => {\n'+c.TS+'\n});\n',ts.ScriptTarget.Latest,true).parseDiagnostics.map(d=>ts.flattenDiagnosticMessageText(d.messageText,' ')),nearest:m.exports.findNearestSpecAnnotation(c.Source,999),hover:c.Source.match(eval(hover)),drift_spec:c.Source.match(eval(spec)),drift_acs:[...c.Source.matchAll(eval(ac))].map(x=>Array.from(x))}))}));
'''
extension = json.loads(run(['node', '-e', node], input=json.dumps(cases)))
output = {'baseline_commit': run(['git', 'rev-parse', 'HEAD']).strip(), 'cases': base['cases'], 'reachability_counterfactual_cases': tightened['cases'], 'extension': extension, 'provenance':provenance}
for result in (base, tightened):
    for case in result['cases']:
        fixture = next(c for c in cases if c['ID'] == case['id'])
        try:
            compile(fixture['Source']+'\ndef test_plain():\n'+fixture['Py']+'\n', '<wrapper>', 'exec')
            case['wrapper_syntax']['py'] = 'valid syntax'
        except SyntaxError as err:
            case['wrapper_syntax']['py'] = f'invalid syntax: {err.msg} at line {err.lineno}'
        diagnostics = next(c for c in extension['cases'] if c['id']==case['id'])['ts_wrapper_syntax']
        case['wrapper_syntax']['ts'] = 'valid syntax' if not diagnostics else diagnostics
for case_id in ('runtime-ac-only', 'runtime-spec-only', 'bare-log-pair', 'helper-pair'):
    old_case = next(c for c in base['cases'] if c['id'] == case_id)
    new_case = next(c for c in tightened['cases'] if c['id'] == case_id)
    assert not old_case['reachability']['go'], case_id
    assert new_case['reachability']['go'][0]['kind'] == 'unreachable_annotation', case_id
for lang, ids in {'ts':('runtime-ac-only','runtime-spec-only'),
                  'py':('python-runtime-ac-only','python-runtime-spec-only')}.items():
    for case_id in ids:
        old_case = next(c for c in base['cases'] if c['id']==case_id)
        new_case = next(c for c in tightened['cases'] if c['id']==case_id)
        assert old_case['wrapper_syntax'][lang]=='valid syntax', (case_id,lang)
        assert not old_case['reachability'][lang], (case_id,lang)
        assert new_case['reachability'][lang][0]['kind']=='unreachable_annotation', (case_id,lang)
for lang,case_id in (('go','slash'),('ts','slash'),('py','python-runtime-both')):
    for result in (base,tightened):
        case=next(c for c in result['cases'] if c['id']==case_id)
        assert case['wrapper_syntax'][lang]=='valid syntax', (case_id,lang)
        assert not case['reachability'][lang], (case_id,lang)
        assert case['reachability_without_runtime_control'][lang][0]['kind']=='unreachable_annotation', (case_id,lang)
assert discover_test_files()==files, 'test inventory changed during measurement; rerun'
assert source_hashes()==hashes, 'measured files changed during measurement; rerun'
(HERE / 'baseline.json').write_text(json.dumps(output, indent=2) + '\n')
def inventory(ds):
    return sorted({re.match(r'(.+?:\d+) declares @ac ', d['message']).group(1) for d in ds})
report = {'current_locations':inventory(base['dogfood']), 'tightened_locations':inventory(tightened['dogfood']), 'added_locations':inventory(added), 'provenance':provenance, 'baseline_commit': output['baseline_commit'], 'strictness': 'threshold', 'discovered_files': files, 'current_diagnostics': base['dogfood'], 'tightened_diagnostics': tightened['dogfood'], 'added_diagnostics': added, 'counts': {'files': len(files), 'current':len(base['dogfood']), 'tightened':len(tightened['dogfood']), 'added':len(added), 'current_unique_source_annotations':len(inventory(base['dogfood'])), 'added_unique_source_annotations':len(inventory(added)), 'current_by_kind':{k:sum(d['kind']==k for d in base['dogfood']) for k in sorted({d['kind'] for d in base['dogfood']})}}}
(HERE / 'dogfood.json').write_text(json.dumps(report, indent=2) + '\n')
print(json.dumps(report['counts']))
