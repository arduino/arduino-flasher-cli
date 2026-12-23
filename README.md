# Arduino Flasher CLI

A tool to download and flash Debian images on the board.

## Docs

For a full guide on how to use it, see the [Flash a Linux Image](https://docs.arduino.cc/software/app-lab/configure/flash/#use-the-arduino-flasher-cli) tutorial.

## Build and test it locally

Build it with `task build` and run:

```sh
# Flash the most recent Debian image for the UNO Q
./build/arduino-flasher-cli flash unoq

# Flash a local image. It works with either an archived or extracted image
./build/arduino-flasher-cli flash path/to/downloaded/image
```

## Image store

The flasher can save the images it downloads, so you do not download the same image again when you flash another board. The images are saved in the `arduino-flasher-cli` folder of your user cache: `~/.cache` on Linux, `~/Library/Caches` on macOS, `%LocalAppData%` on Windows.

To save an image, use `download`, or `flash` with `--keep`. The flash wizard asks if you want to save it. `flash` always uses a saved image when there is one.

If a flash stops or fails, run it again: it does not download the image again from the start.

```sh
arduino-flasher-cli download unoq                              # save the latest image
arduino-flasher-cli flash unoq --keep                          # flash, and save the image
arduino-flasher-cli list unoq                                  # the STORED column shows the saved images
arduino-flasher-cli store                                      # show the image store folder and the space it uses
arduino-flasher-cli store list                                 # list the saved images and their size
arduino-flasher-cli store remove unoq --version 20250915-173   # delete one saved image
arduino-flasher-cli store prune                                # delete the files left by stopped or failed flashes
arduino-flasher-cli store prune --all                          # delete everything in the image store
```

To use another folder, for example on a disk with more space, add `--store-dir <folder>` to every command. `download --dest-dir` does not use the image store.

A flash from App Lab uses the same image store: it uses an image saved by the CLI, and it continues a download that a stopped CLI flash left.

## Read an additional index

Only the published indexes are read by default. `ARDUINO_FLASHER_ADDITIONAL_URLS`
adds more, separated by commas or newlines, and they are read _alongside_ the
published ones rather than instead of them:

```sh
ARDUINO_FLASHER_ADDITIONAL_URLS="http://127.0.0.1:3001/debian-im/Stable/info.json" \
  ./build/arduino-flasher-cli list
```

`ARDUINO_FLASHER_ADDITIONAL_HEADERS` adds HTTP headers, one `Name: value` per
line, sent both when reading an index and when downloading the image it points
at, for a host that asks to be authenticated:

```sh
ARDUINO_FLASHER_ADDITIONAL_HEADERS="Authorization: Bearer $TOKEN" \
  ./build/arduino-flasher-cli list
```

An index that cannot be read is reported as a warning and the others are still
listed. One that is not published yet is passed over in silence.

## Update QDL version

flasher-cli embeds a statically builded [qdl](https://github.com/linux-msm/qdl) binary taken from the https://github.com/arduino/qdl-packing repo. To update the qdl version you need to:

1. Make sure the qdl-packing repo has the desired version of qdl (check the release page [here](https://github.com/arduino/qdl-packing/releases)) if not, create a PR to update it.

2. Update the `TAG` variable in script `internal/artifacts/download_resources.sh` to the desired version.

3. Test that everything works by running `task clean build` and testing the resulting binary.

4. Create a new release of flasher-cli, the build process will automatically download and embed the new qdl binary.
