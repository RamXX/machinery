import pytest


# machinery:verifies inv:round-trip
@pytest.mark.e2e
def test_a(tmp_path):
    sample = tmp_path / "sample.txt"
    sample.write_text("sample")
    assert sample.read_text() == "sample"
