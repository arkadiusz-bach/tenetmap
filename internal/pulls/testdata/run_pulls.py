"""The runner of paritytest with the steps of fakectl.py: run_pulls.py ROOT < steps.json."""
import os
import runpy
import sys

here = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, here)
runpy.run_path(os.path.join(here, "..", "..", "paritytest", "run.py"), run_name="__main__")
