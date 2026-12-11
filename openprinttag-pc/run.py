"""Start the OpenPrintTag PC app from anywhere: python run.py [--port 8765] [--no-browser]"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

from opt_pc.server import main  # noqa: E402

main()
