`hermes` is a command line tool that decrypts licensed `.ipa` app packages using FairPlay state provisioned for the Apple Account that acquired them. This is for educational research only and it does not grant you access to apps you do not have a liecnse for.

## Requirements

* macOS, Linux or Window.
* An Apple Account that owns the app.

## Usage

To get started, run the following command.

    $ hermes --help
    Usage: hermes [flags] [ipa path]
    Decrypt a licensed IPA with your Apple account.
      -i string
            shorthand for --interface (default "en0")
      -interface string
            built-in Mac network interface (default "en0")
      -o string
            shorthand for --output
      -output string
            optional output IPA path; defaults beside the input with a -decrypted suffix

Decrypt an app package by passing its path.

    $ hermes App.ipa

`hermes` prompts for the Apple Account that acquired the app. Subsequent runs do not require you to authenticate on the same machine.

## Compiling

The tool can be compiled using the Go toolchain.

    $ make build

Unit tests can be executed with the following command.

    $ make test

Run the complete formatting, lint, test, platform, and build checks before submitting changes.

    $ make check

## License

`hermes` is released under the [MIT license](https://github.com/majd/hermes/blob/main/LICENSE).
