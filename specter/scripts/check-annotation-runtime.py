#!/usr/bin/env python3
"""Generate/verify measured Node/Python literal projections for spec-check AC-54."""
import argparse, json, pathlib, subprocess, sys
ROOT = pathlib.Path(__file__).resolve().parents[1]
DEST = ROOT / 'testdata/annotation/checker-runtime.json'
BODY_EXCLUDED = ['AC-11-069','AC-11-073','AC-11-079','AC-12-084','AC-12-085','AC-05-138','AC-11-146']
NAME_EXCLUDED = ['AC-12-084','AC-12-085']
def run(command):
    return subprocess.run(command, check=True, capture_output=True).stdout.decode("utf-8")

def measure():
    cases = json.loads((ROOT/'testdata/annotation/contract.json').read_text())['cases']
    rows = []
    for language in ['ts','python']:
        for context in ['body','name'] if language == 'ts' else ['body']:
            for case in cases:
                if context == 'name' and case['context'] != 'name': continue
                if case['id'] in (BODY_EXCLUDED if context == 'body' else NAME_EXCLUDED): continue
                literal = json.dumps(case['text'], ensure_ascii=True) if language == 'ts' else repr(case['text'])
                if language == 'ts':
                    source = 'const value='+literal+';process.stdout.write(JSON.stringify(value));'
                    decoded = json.loads(run(['node','-e',source]))
                    emitted = decoded if context == 'name' else run(['node','-e','console.log('+literal+');'])
                else:
                    source = 'import json\nvalue='+literal+'\nprint(json.dumps(value))'
                    decoded = json.loads(run([sys.executable,'-c',source]))
                    emitted = run([sys.executable,'-c','print('+literal+')'])
                assert decoded == case['text'], case['id']
                rows.append(dict(language=language,context=context,id=case['id'],literal=literal,decoded=decoded,emitted=emitted))
    controls = []
    for language in ['ts', 'python']:
        for index, literal in enumerate([r'"// @spec ma-\x73pec\n// @ac AC-\u00301"', r'"// @spec ma-\u0073pec\n// @ac AC-\x301"']):
            if language == 'ts':
                decoded = json.loads(run(['node', '-e', 'process.stdout.write(JSON.stringify('+literal+'));']))
                emitted = run(['node', '-e', 'console.log('+literal+');'])
            else:
                decoded = json.loads(run([sys.executable, '-c', 'import json;print(json.dumps('+literal+'))']))
                emitted = run([sys.executable, '-c', 'print('+literal+')'])
            assert decoded == '// @spec ma-spec\n// @ac AC-01'
            assert emitted == decoded + '\n'
            controls.append(dict(language=language, context='body', id='escape-'+str(index), literal=literal, decoded=decoded, emitted=emitted))
    return dict(controls=controls,generator='scripts/check-annotation-runtime.py',runtime_versions=dict(node=run(['node','--version']).strip(),python=run([sys.executable,'--version']).strip()),body_excluded=BODY_EXCLUDED,name_excluded=NAME_EXCLUDED,projections=rows)

if __name__ == '__main__':
    parser=argparse.ArgumentParser(); parser.add_argument('--generate',action='store_true'); args=parser.parse_args()
    first=measure(); second=measure(); assert first == second, 'runtime nondeterminism'
    if args.generate:
        if DEST.exists():
            previous = json.loads(DEST.read_text())
            assert previous['projections'] == first['projections'], 'STOP: measured corpus emission changed; review transport before replacing fixture'
        DEST.write_text(json.dumps(first,ensure_ascii=True,indent=2)+'\n')
    else:
        stored=json.loads(DEST.read_text())
        # Runtime upgrades are reported; values and literal constructions must remain exact.
        assert {k:v for k,v in first.items() if k != 'runtime_versions'} == {k:v for k,v in stored.items() if k != 'runtime_versions'}, 'projection fixture drift'
    print('verified',len(first['projections']),'projections twice;',first['runtime_versions'])
