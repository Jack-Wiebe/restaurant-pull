import Combine
import Foundation
import ShareCore

@MainActor
final class ShareViewModel: ObservableObject {
    enum State: Equatable {
        case loading
        case ready
        case sending
        case sent
        case failed(String)
    }

    @Published var payload = SharePayload()
    @Published var state: State = .loading

    func update(_ newPayload: SharePayload) {
        payload = newPayload
        if state == .loading {
            state = .ready
        }
    }

    func send() async throws {
        let config = IngestConfig(endpoint: Secrets.ingestURL, token: Secrets.appToken)
        try await IngestClient(config: config).send(payload)
        state = .sent
    }
}
