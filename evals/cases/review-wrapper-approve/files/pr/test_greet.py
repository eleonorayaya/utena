import io
import unittest
from contextlib import redirect_stdout

import greet


class GreetTest(unittest.TestCase):
    def test_greet(self):
        self.assertEqual(greet.greet("Ada"), "Hello, Ada!")

    def test_greet_shout(self):
        self.assertEqual(greet.greet("Ada", shout=True), "HELLO, ADA!")

    def test_cli(self):
        out = io.StringIO()
        with redirect_stdout(out):
            greet.main(["Ada"])
        self.assertEqual(out.getvalue(), "Hello, Ada!\n")

    def test_cli_shout(self):
        out = io.StringIO()
        with redirect_stdout(out):
            greet.main(["Ada", "--shout"])
        self.assertEqual(out.getvalue(), "HELLO, ADA!\n")


if __name__ == "__main__":
    unittest.main()
