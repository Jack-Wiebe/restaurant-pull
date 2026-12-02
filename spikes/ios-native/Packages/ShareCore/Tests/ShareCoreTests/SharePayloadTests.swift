import XCTest
@testable import ShareCore

final class SharePayloadTests: XCTestCase {
    func testRecognizesInstagramURL() {
        let payload = SharePayload(urlString: "https://www.instagram.com/p/ABC123/")
        XCTAssertTrue(payload.isInstagram)
        XCTAssertEqual(payload.url?.absoluteString, "https://www.instagram.com/p/ABC123/")
    }

    func testNonInstagramURL() {
        let payload = SharePayload(urlString: "https://example.com/pizza")
        XCTAssertFalse(payload.isInstagram)
    }

    func testNormalizesWhitespaceText() {
        XCTAssertEqual(SharePayload(text: "  hello  ").normalizedText, "hello")
        XCTAssertNil(SharePayload(text: "   ").normalizedText)
    }

    func testRequestBodyOmitsEmptyValues() {
        let payload = SharePayload(urlString: "https://instagram.com/p/x", text: " ")
        XCTAssertEqual(payload.requestBody, ["url": "https://instagram.com/p/x"])
    }

    func testEmptyPayloadHasNoContent() {
        XCTAssertFalse(SharePayload().hasContent)
        XCTAssertFalse(SharePayload(text: "  ").hasContent)
        XCTAssertTrue(SharePayload(text: "pizza").hasContent)
    }

    func testMakeRequestSetsMethodHeadersAndBody() throws {
        let config = IngestConfig(
            endpoint: URL(string: "https://example.com/ingest")!,
            token: "secret-token"
        )
        let client = IngestClient(config: config)
        let request = try client.makeRequest(
            for: SharePayload(urlString: "https://instagram.com/p/x", text: "Toronto pizza")
        )

        XCTAssertEqual(request.httpMethod, "POST")
        XCTAssertEqual(request.value(forHTTPHeaderField: "x-app-token"), "secret-token")
        XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), "application/json")

        let body = try XCTUnwrap(request.httpBody)
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: body) as? [String: String])
        XCTAssertEqual(json["url"], "https://instagram.com/p/x")
        XCTAssertEqual(json["text"], "Toronto pizza")
    }

    func testMakeRequestRejectsEmptyPayload() {
        let client = IngestClient(
            config: IngestConfig(endpoint: URL(string: "https://example.com")!, token: "t")
        )
        XCTAssertThrowsError(try client.makeRequest(for: SharePayload())) { error in
            XCTAssertEqual(error as? IngestError, .emptyPayload)
        }
    }
}
