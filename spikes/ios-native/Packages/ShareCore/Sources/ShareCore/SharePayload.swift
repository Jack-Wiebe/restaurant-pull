import Foundation

public struct SharePayload: Equatable, Sendable {
    public var url: URL?
    public var text: String?

    public init(url: URL? = nil, text: String? = nil) {
        self.url = url
        self.text = text
    }

    public init(urlString: String? = nil, text: String? = nil) {
        self.url = urlString.flatMap {
            URL(string: $0.trimmingCharacters(in: .whitespacesAndNewlines))
        }
        self.text = text
    }

    public var normalizedText: String? {
        guard let text else { return nil }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    public var hasContent: Bool {
        url != nil || normalizedText != nil
    }

    public var isInstagram: Bool {
        guard let host = url?.host?.lowercased() else { return false }
        return host == "instagram.com" || host.hasSuffix(".instagram.com")
    }

    public var requestBody: [String: String] {
        var body: [String: String] = [:]
        if let url { body["url"] = url.absoluteString }
        if let normalizedText { body["text"] = normalizedText }
        return body
    }
}
