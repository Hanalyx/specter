import json
import tempfile
import unittest
from pathlib import Path

from replay_checks import check_go_version, check_packages, results


class ReplayChecks(unittest.TestCase):
    def test_empty_evidence_requires_an_explicit_array(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'data.json'
            path.write_text('{"results": []}')
            self.assertEqual(results(path), [])
            for bad in ['{}', '{"results": null}', '{"results": {}}', '[]']:
                path.write_text(bad)
                with self.assertRaises(ValueError):
                    results(path)

    def test_runner_version_is_exact(self):
        check_go_version('go version go1.27.3 linux/amd64\n')
        for bad in ['go1.27.30', 'go1.27.3rc1', 'go1.27.5']:
            with self.assertRaises(ValueError):
                check_go_version(f'go version {bad} linux/amd64')

    def test_both_typescript_versions(self):
        with tempfile.TemporaryDirectory() as tmp:
            installs = [Path(tmp) / tool for tool in ['jest', 'vitest']]
            for install in installs:
                recipe = Path(__file__).parent / 'js' / (install.name + '-package.json')
                for name, version in json.loads(recipe.read_text())['devDependencies'].items():
                    path = install / name / 'package.json'
                    path.parent.mkdir(parents=True)
                    path.write_text(json.dumps({'version': version}))
            check_packages(*installs)
            for install in installs:
                path = install / 'typescript/package.json'
                good = path.read_text()
                path.write_text('{"version": "5.9.30"}')
                with self.assertRaises(ValueError):
                    check_packages(*installs)
                path.write_text(good)
