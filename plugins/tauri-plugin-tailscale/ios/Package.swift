// swift-tools-version:5.3
import PackageDescription

let package = Package(
  name: "tauri-plugin-tailscale",
  platforms: [
    .iOS(.v13),
  ],
  products: [
    .library(
      name: "tauri-plugin-tailscale",
      type: .static,
      targets: ["tauri-plugin-tailscale"])
  ],
  dependencies: [
    .package(name: "Tauri", path: "../.tauri/tauri-api")
  ],
  targets: [
    .target(
      name: "tauri-plugin-tailscale",
      dependencies: [
        .byName(name: "Tauri")
      ],
      path: "Sources")
  ]
)
