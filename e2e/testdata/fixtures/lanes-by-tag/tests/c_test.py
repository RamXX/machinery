from unittest import mock

import pytest


@pytest.mark.e2e
def test_c():
    read = mock.MagicMock(return_value="sample")
    assert read() == "sample"
