# Zapret Manager Android

Modular Android network tools manager using the StressOzz interface and independent signed ZIP components. Root is required.

This repository starts with a clean history and contains an audited source snapshot. It does not contain device settings, signing keys, development reports or the original working Git history.

Development components and their public catalog: https://github.com/hexq1/Zapret-Manager-Android-Packages

The current snapshot includes platform and component adapters. Some component builders still require pinned upstream source material; those components are not advertised as ready releases until their source and build prerequisites are published. Android device support is feature dependent.

Sources in this project are governed by the included GPL-3.0 license, except separately identified third-party material. StressOzz code and resources are Apache-2.0; the original Rust Telegram transport is MIT. Keep the corresponding third-party notices when redistributing.

Local checks: `cd platform/core && go test ./...`; shared packages have their own Go modules. Build the Android project with JDK 17 and a compatible Android SDK. Never add private signing keys to CI.
