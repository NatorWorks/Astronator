# Astronator

[Deutsch](README.md) | **English**

Calibrate, register, stack and edit astrophotography images, with built-in AI. For Linux and Windows. No license key, no account, no internet connection needed.

![Orion Nebula M 42, developed automatically](bilder/m42.jpg)

*Orion Nebula M 42: 8 exposures of 20 seconds each (Seestar S50), developed with one click.*

## Features

- **Load:** RAW files from all major camera makers, FITS, TIFF, PNG and JPEG
- **Calibrate:** darks, flats, bias and dark flats, multiple nights, hot pixels
- **Register:** on stars or on a comet, with distortion correction and mosaics
- **Stack:** live stack to watch the progress, cloud detection, satellite trail rejection, quality weighting, drizzle, HDR, star trails
- **Astro AI:** noise reduction, sharpening, star separation and fully automatic development, all on your own computer, optionally on the graphics card (Vulkan)
- **Edit:** remove light pollution with AI or sample points, repair dark star cores, calibrate star colors, combine narrowband channels and much more
- **Hand over:** open finished images directly in RAW converters and other programs, several at once if you like
- **Use:** English and German, drag and drop for files and folders

![Editing with AI](bilder/bearbeiten-en.png)

## Screenshots

**Live stack:** watch the stack grow while it is being calculated.

![Live stack](bilder/livestack-en.png)

**Drag and drop:** simply drag files and whole folders into the window.

![Drag and drop](bilder/ablegen-en.png)

**Remove background:** with AI or with your own sample points.

![Remove background](bilder/messpunkte-en.png)

**Image quality:** find poor exposures and deselect them.

![Image quality](bilder/diagramm-en.png)

**Hand over:** open the finished image directly in other programs.

![Hand over](bilder/uebergabe-en.png)

## Install

Ready-made packages are available under **Releases**. You need a 64-bit Intel or AMD processor.

| System | How to install |
|---|---|
| Debian, Ubuntu, Linux Mint | `sudo apt install ./astronator_*_amd64.deb` |
| Fedora | `sudo dnf install ./astronator-*.x86_64.rpm` |
| Windows 10/11 | Run `Astronator-Setup.exe`. The file is not signed, so SmartScreen may show a warning. |

Astronator runs in its own window, not in a browser. On Linux it uses WebKitGTK, which is installed along with the package. On Windows it uses Microsoft's WebView2 component, which is part of Windows 11 and present on most Windows 10 systems.

Quick start: load your lights with "Lights", click "Stack everything", then "Develop image automatically" and "Save".

## The AI

![Comparison](bilder/ki-vergleich-en.jpg)

*Orion Nebula M 42: the stack on the left, without stars in the middle, denoised on the right.*

The four neural networks were trained specifically for Astronator, using simulated sky images and noise taken from the author's own exposures. No third-party photos were used. See [ki-training](ki-training/README.md) (in German) for the training scripts.

Known limits: very small galaxies may be mistaken for stars. Where a bright star sat inside a nebula, a faint spot may remain after star removal.

## Build it yourself

You need Go 1.24 or newer, Python 3 and:

```bash
pip install ziglang nfpm
bash build.sh          # Linux and Windows
bash build.sh linux    # Linux binary only
```

The results are placed in `dist`. Building is done on Linux.

## Contribute

Bug reports and suggestions are welcome under **Issues**. Please check raw files before attaching them: FITS files often contain the coordinates of your observing site.

If you like, you can [support the project with a coffee](https://www.paypal.me/saschapape).

## License

© 2026 Sascha Pape. Astronator is free software under the [GNU General Public License 3](LICENSE) and comes without any warranty. An AI assistant was used during development. All third-party components are listed in the [license overview](LIZENZEN.md), with their full texts in [LIZENZEN.txt](LIZENZEN.txt). Their source code is attached to each release.
