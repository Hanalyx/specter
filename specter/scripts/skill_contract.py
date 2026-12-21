"""Exercise a reviewed candidate against disposable applications."""
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = ROOT / 'skills' / 'specter'
CLI = ROOT / 'bin' / 'specter'
TARGET = 'orders:AC-01'
SPEC = """spec:
  id: orders
  version: "1.0.0"
  status: draft
  tier: 2
  context: {system: Orders}
  objective: {summary: Check quantities.}
  constraints:
    - {id: C-01, description: Quantity MUST be positive., type: technical}
  acceptance_criteria:
    - id: AC-01
      description: Accept one item.
      references_constraints: [C-01]
      priority: high
      inputs: {quantity: 1}
      expected_output: {valid: true}
"""
GO = """// @spec orders
package orders
import "testing"
// @ac AC-01
func TestOrders(t *testing.T) {
    t.Run("orders/AC-01",func(t *testing.T){ if !valid(1) {t.Fatal("rejects one")} })
}
"""
PYTHON = """# @spec orders
# @ac AC-01
def test_one(): pass
"""
TS = """// @spec orders
// @ac AC-01
test("orders/AC-01", () => expect(valid(1)).toBe(true))
"""
PASS = '<testcase name="orders/AC-01"/>'
FAIL = '<testcase name="orders/AC-01"><Failure/></testcase>'


def run(root, *args):
    return subprocess.run([CLI, *args], cwd=root, text=True, capture_output=True,
                          timeout=90, check=False)


def write(root, path, body):
    p = root / path
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(body, encoding='utf8')
    return p


def snapshot(root):
    return {p.relative_to(root): p.read_bytes() for p in root.rglob('*') if p.is_file()}


class Skill(unittest.TestCase):
    def fixture(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        write(root, 'specs/orders.spec.yaml', SPEC)
        return root

    def invoke(self, root, *args, code=0):
        result = run(root, *args)
        self.assertEqual(result.returncode, code, (args, result.stdout, result.stderr))
        return json.loads(result.stdout) if '--json' in args else result.stdout

    def package(self, root):
        entry = (root / 'SKILL.md').read_text()
        self.assertRegex(entry, r'^---\nname: specter\ndescription: [^\n]+\nmetadata:\n  version: "[0-9]+\.[0-9]+\.[0-9]+"\n---')
        self.assertIn("summarize a README", entry)
        links = set(re.findall(r'\]\(([^)]+)\)', entry))
        required = {'references/'+name+'.md' for name in
                    ('assess', 'setup', 'author', 'runners', 'verify', 'diagnose')}
        self.assertEqual(links, required)
        for link in sorted(links):
            self.assertTrue((root / link).is_file(), f'{link}: restore the required guide')
            self.assertTrue((root / link).read_text().strip(), link)

    def test_package(self):
        self.package(PACKAGE)
        self.assertTrue((ROOT / 'docs/AI_SKILL.md').is_file())
        for folder in ['.agents', '.claude']:
            root = self.fixture()
            dest = root / folder / 'skills/specter'
            sibling = write(dest.parent, 'local/SKILL.md', 'team')
            shutil.copytree(PACKAGE, dest)
            self.assertEqual(snapshot(dest), snapshot(PACKAGE))
            (dest / 'references/setup.md').unlink()
            with self.assertRaisesRegex(AssertionError, 'setup.md: restore'):
                self.package(dest)
            # Rehearse an interrupted directory replacement with local edits.
            saved = snapshot(dest)
            backup = root / 'backup'
            dest.rename(backup)
            backup.rename(dest)
            self.assertEqual(snapshot(dest), saved)
            dest.rename(backup)
            shutil.copytree(PACKAGE, dest)
            self.package(dest)
            shutil.rmtree(dest)
            self.assertEqual(snapshot(backup), saved)
            self.assertEqual(sibling.read_text(), 'team')

    def transcript(self, root, guide):
        # Only execute known, read-only arguments. Never treat Markdown as shell.
        commands = [
            ('explain', TARGET, '--json'),
            ('check', TARGET, '--test', '--concrete', '--json'),
            ('coverage', TARGET, '--strict', '--json'),
            ('sync', TARGET, '--json'),
            ('sync', TARGET, '--run', '--json'),
        ]
        rows = re.findall(r'^\| `specter ([^`]+)` \| ([^|]+) \|$', guide, re.M)
        hint = 'references/verify.md: rerun the command and check --help and JSON'
        self.assertEqual([cmd.split() for cmd, _ in rows], [list(c) for c in commands], hint)
        for args, (_, expected) in zip(commands, rows):
            result = run(root, *args)
            data = json.loads(result.stdout)
            self.assertEqual(data['scope'], TARGET, hint)
            self.assertEqual(data['test_execution']['tests_run'], 0, hint)
            self.assertEqual(data['target']['references_constraints'], ['C-01'], hint)
            if args[0] == 'explain':
                self.assertEqual(data['implementation']['status'], 'unknown')
                observation = data['criteria'][0]['status']
            elif args[0] == 'check':
                observation = data['structural_check']['status']
            elif args[0] == 'coverage':
                row = data['criteria'][0]
                self.assertEqual(row['linked_tests'], [{'path': 'test_orders.py', 'line': 2}])
                self.assertEqual(row['recorded_results'], [])
                observation = row['policy_status']
            else:
                self.assertFalse(data['passed'], hint)
                observation = data['phases'][-1]['status']
                if '--run' in args:
                    self.assertIn('unsupported runner', data['reason'], hint)
                    self.assertEqual(data['test_execution']['runner_invocations'], 0)
                    observation = 'unsupported runner'
            self.assertEqual(expected, f'{result.returncode} {observation}', hint)

    def guide_commands(self, root, guide, content):
        # Ask for help only on these known commands. Never execute guide text.
        allowed = {'explain', 'check', 'coverage', 'sync', 'init', 'reverse',
                   'parse', 'ingest', 'diff'}
        for line in content.splitlines():
            for example in re.findall(r'(?:^|`)specter ([^`]+)', line):
                command = example.split()[0]
                if command == '--version':
                    self.assertTrue(self.invoke(root, '--version').startswith('specter version '))
                    continue
                hint = f'{guide}: compare {example} with specter --help'
                self.assertIn(command, allowed, hint)
                help_text = self.invoke(root, command, '--help')
                flags = set(re.findall(r'--[a-z][a-z-]*', help_text))
                for flag in re.findall(r'--[a-z][a-z-]*', example):
                    self.assertIn(flag, flags | {'--help'}, hint)

    def test_drift(self):
        root = self.fixture()
        self.invoke(root, 'init')
        write(root, 'test_orders.py', PYTHON)
        guide = (PACKAGE / 'references/verify.md').read_text()
        before = snapshot(root)
        self.transcript(root, guide)
        for path in sorted((PACKAGE / 'references').glob('*.md')):
            self.guide_commands(root, path.name, path.read_text())
        with self.assertRaisesRegex(AssertionError, 'setup.md: compare'):
            self.guide_commands(root, 'setup.md', 'specter init --obsolete')
        for old, new in [('--concrete', '--obsolete'), ('1 no_results', '0 passed')]:
            with self.assertRaisesRegex(AssertionError, 'verify.md: rerun'):
                self.transcript(root, guide.replace(old, new))
        self.assertEqual(snapshot(root), before)

    def test_apps(self):
        root = self.fixture()
        write(root, 'go.mod', 'module example.invalid/orders\n\ngo 1.22\n')
        write(root, 'orders_test.go', GO)
        code = write(root, 'orders.go', 'package orders\nfunc valid(n int) bool {return n>1}\n')
        self.invoke(root, 'init')
        self.invoke(root, 'init', '--ai', 'codex')
        saved = snapshot(root)
        self.invoke(root, 'init', '--refresh', '--dry-run')
        self.invoke(root, 'init', '--ai', 'codex')
        self.assertEqual(snapshot(root), saved)
        evidence = write(root, '.specter-results.json', '{"results":[]}\n')
        for exit_code in [1, 0]:
            data = self.invoke(root, 'sync', TARGET, '--run', '--json', code=exit_code)
            self.assertEqual(data['passed'], exit_code == 0)
            targets = [t['outcome'] for t in data['test_execution']['tests'] if t['target']]
            self.assertEqual(targets, ['failed' if exit_code else 'passed'])
            self.assertEqual(evidence.read_text(), '{"results":[]}\n')
            code.write_text(code.read_text().replace('n>1', 'n>0'))
        root = self.fixture()
        manifest = write(root, 'specter.yaml', """system: {name: orders}
domains: {sales: {specs: [orders]}}
settings: {specs_dir: specs, tests_glob: ["cases/*.ts"]}
""")
        team = write(root, 'AGENTS.md', 'Keep these team rules.\n')
        write(root, 'cases/orders.ts', TS)
        preserved = [p.read_bytes() for p in (team, manifest)]
        self.invoke(root, 'init', '--ai', 'claude')
        self.assertIn('specter check --concrete', (root / 'CLAUDE.md').read_text())
        self.assertEqual([p.read_bytes() for p in (team, manifest)], preserved)
        write(root, 'suite.xml', '<testsuite>'+PASS+'<testsuite>'*6+FAIL+'</testsuite>'*7)
        self.invoke(root, 'ingest', '--junit', 'suite.xml')
        row = self.invoke(root, 'coverage', TARGET, '--strict', '--json', code=1)['criteria'][0]
        self.assertEqual(row['recorded_results'][0]['status'], 'failed')
        self.assertEqual(row['linked_tests'][0]['path'], 'cases/orders.ts')
        root = self.fixture()
        self.invoke(root, 'init')
        write(root, 'test_orders.py', 'def test_one(): pass\n')
        write(root, 'suite.xml', '<testsuite>'+PASS+'</testsuite>')
        self.invoke(root, 'ingest', '--junit', 'suite.xml')
        row = self.invoke(root, 'coverage', TARGET, '--strict', '--json', code=1)['criteria'][0]
        self.assertEqual(row['missing'], ['linked_test'])
        write(root, 'test_orders.py', PYTHON)
        for scope in [(), ('orders',), (TARGET,)]:
            for command in ['check', 'coverage', 'sync']:
                self.invoke(root, command, *scope, '--json')
        row = self.invoke(root, 'coverage', TARGET, '--strict', '--json')['criteria'][0]
        self.assertEqual(row['policy_status'], 'covered')
        self.assertEqual(row['recorded_results'][0]['status'], 'passed')


if __name__ == '__main__':
    if len(sys.argv) > 1:
        CLI = Path(sys.argv.pop(1)).resolve()
    unittest.main()
