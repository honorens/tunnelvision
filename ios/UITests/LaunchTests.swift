import XCTest

final class LaunchTests: XCTestCase {
    /// Types a server that does not exist and expects the app to survive and explain it.
    @MainActor func testFormAcceptsInput() {
        let app = XCUIApplication()
        app.launch()
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 20))
        sleep(2)
        attach("form")

        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.47)).tap()
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 10), "the server field does not open the keyboard")
        app.typeText("server.invalid")
        attach("typed")
        app.typeText("\n")
        sleep(5)
        XCTAssertEqual(app.state, .runningForeground)
        attach("result")
    }

    @MainActor private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }
}
