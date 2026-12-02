import Foundation

public struct IngestConfig: Sendable {
    public let endpoint: URL
    public let token: String

    public init(endpoint: URL, token: String) {
        self.endpoint = endpoint
        self.token = token
    }
}

public enum IngestError: Error, Equatable {
    case emptyPayload
    case badStatus(Int)
}

public struct IngestClient {
    public let config: IngestConfig
    private let session: URLSession

    public init(config: IngestConfig, session: URLSession = .shared) {
        self.config = config
        self.session = session
    }

    public func makeRequest(for payload: SharePayload) throws -> URLRequest {
        guard payload.hasContent else { throw IngestError.emptyPayload }

        var request = URLRequest(url: config.endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(config.token, forHTTPHeaderField: "x-app-token")
        request.httpBody = try JSONSerialization.data(withJSONObject: payload.requestBody, options: [])
        return request
    }

    public func send(_ payload: SharePayload) async throws {
        let request = try makeRequest(for: payload)
        let (_, response) = try await session.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw IngestError.badStatus(-1)
        }
        guard (200..<300).contains(http.statusCode) else {
            throw IngestError.badStatus(http.statusCode)
        }
    }
}
