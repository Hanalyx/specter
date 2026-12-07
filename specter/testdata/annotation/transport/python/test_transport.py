import logging
import warnings
from unittest.mock import Mock
import pytest

# @spec transport-spec
# @ac AC-01
def test_print():
    print('// @spec transport-spec')
    print('// @ac AC-01')

# @spec transport-spec
# @ac AC-01
def test_logging():
    logging.warning('// @spec transport-spec')
    logging.warning('// @ac AC-01')

# @spec transport-spec
# @ac AC-01
def test_warning():
    warnings.warn('// @spec transport-spec')
    warnings.warn('// @ac AC-01')

# @spec transport-spec
# @ac AC-01
def test_mock():
    receiver = Mock()
    receiver.warn('// @spec transport-spec')
    receiver.warn('// @ac AC-01')

# @spec transport-spec
# @ac AC-01
def test_interleave():
    print('// @spec transport-spec')
    logging.warning('// @spec other-spec')
    logging.warning('// @ac AC-02')
    print('// @ac AC-01')

# @spec transport-spec
# @ac AC-01
def test_duplicate():
    print('// @spec transport-spec')
    logging.warning('// @spec other-spec')
    print('// @ac AC-01 AC-01')
    logging.warning('// @ac AC-02 AC-02')
    print('// @spec other-spec')
    print('// @ac AC-02')

# @spec transport-spec
# @ac AC-01
def test_split_spec():
    print('// @spec transport-spec')

# @spec transport-spec
# @ac AC-01
def test_split_ac():
    print('// @ac AC-01')

@pytest.mark.parametrize('value', [0], ids=['transport-spec/AC-01'])
def test_name(value):
    print('// @spec other-spec')
    print('// @ac AC-02')
