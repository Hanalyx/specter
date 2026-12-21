"""Validate the evidence and tool versions before comparing runner pairs."""
import json


def results(path):
    document = json.loads(path.read_text())
    if not isinstance(document, dict) or not isinstance(document.get('results'), list):
        raise ValueError(f'{path}: expected a results array')
    return document['results']


def check_go_version(output):
    fields = output.split()
    if len(fields) != 4 or fields[:3] != ['go', 'version', 'go1.27.3']:
        raise ValueError(f'Unexpected Go version: {output!r}')


def check_packages(jest, vitest):
    for location, packages in [
        (jest, {'jest': '29.7.0', 'jest-junit': '17.0.0', 'ts-jest': '29.4.9'}),
        (vitest, {'vitest': '4.1.12'}),
    ]:
        for name, version in {**packages, 'typescript': '5.9.3'}.items():
            path = location / name / 'package.json'
            if json.loads(path.read_text())['version'] != version:
                raise ValueError(f'{path}: expected {version}')
