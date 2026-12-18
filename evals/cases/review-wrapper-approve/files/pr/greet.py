import argparse


def greet(name, shout=False):
    message = f"Hello, {name}!"
    return message.upper() if shout else message


def main(argv=None):
    parser = argparse.ArgumentParser(description="Print a greeting.")
    parser.add_argument("name")
    parser.add_argument("--shout", action="store_true", help="print the greeting in upper case")
    args = parser.parse_args(argv)
    print(greet(args.name, shout=args.shout))


if __name__ == "__main__":
    main()
