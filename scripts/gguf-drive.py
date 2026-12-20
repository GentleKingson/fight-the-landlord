"""Resolve the Q8_0 files in a public Google Drive folder for Orb setup."""

from html.parser import HTMLParser
import json
import os
import re
import subprocess


class DriveListing(HTMLParser):
    def __init__(self):
        super().__init__()
        self.files = {}
        self.row_id = None

    def handle_starttag(self, tag, attrs):
        fields = dict(attrs)
        if fields.get("role") == "row":
            self.row_id = fields.get("data-id")
        if self.row_id and "data-tooltip" in fields:
            name = fields["data-tooltip"].partition(" ")[0]
            if re.fullmatch(r"[\w-]+", self.row_id):
                self.files[name] = self.row_id
            self.row_id = None


def listing(url):
    result = subprocess.run([
        "curl", "--compressed", "--fail", "--silent", "--location", "--proto", "=https",
        "--max-time", "20", "--max-filesize", "2097152", url,
    ], capture_output=True)
    if result.returncode:
        raise SystemExit(f"Google Drive folder request failed (curl {result.returncode})")
    parser = DriveListing()
    parser.feed(result.stdout.decode())
    return parser.files


if __name__ == "__main__":
    files = listing(os.environ["ORB_GGUF_BASE_URL"])
    if "gguf_q8_0" in files:
        files = listing("https://drive.google.com/drive/folders/" + files["gguf_q8_0"])
    if "tiers_manifest_gguf.json" not in files:
        raise SystemExit("No Q8_0 manifest found. Check the Google Drive folder and sharing settings.")
    print(json.dumps(files))
