// swift-tools-version:5.9
import PackageDescription

// The part of addfolder that an app for iOS needs in Swift. The shell itself is
// a Go package.
let package = Package(
    name: "smsh",
    platforms: [.iOS(.v16)],
    products: [.library(name: "AddedFolders", targets: ["AddedFolders"])],
    targets: [.target(name: "AddedFolders", path: "swift")])
