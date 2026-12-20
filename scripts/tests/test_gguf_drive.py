from pathlib import Path
import runpy
import unittest


DriveListing = runpy.run_path(Path(__file__).resolve().parents[1] / "gguf-drive.py")["DriveListing"]


class DriveListingTest(unittest.TestCase):
    def test_folder_and_file_rows_ignore_unrelated_tooltips(self):
        listing = DriveListing()
        listing.feed('''
            <div data-tooltip="Sort by name"></div>
            <div role="row" data-id="folder-1">
                <div data-tooltip="gguf_q8_0 Shared folder"></div>
                <div data-tooltip="Shared"></div>
            </div>
            <div data-id="file_2" role="row">
                <div data-tooltip="novice.gguf Binary file"></div>
            </div>
        ''')
        self.assertEqual(listing.files, {"gguf_q8_0": "folder-1", "novice.gguf": "file_2"})
