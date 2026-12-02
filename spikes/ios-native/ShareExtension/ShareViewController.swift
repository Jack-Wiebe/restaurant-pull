import UIKit
import SwiftUI
import UniformTypeIdentifiers
import ShareCore

final class ShareViewController: UIViewController {
    private lazy var model = ShareViewModel()
    private var host: UIHostingController<ShareView>?

    override func viewDidLoad() {
        super.viewDidLoad()

        let root = ShareView(
            model: model,
            onCancel: { [weak self] in self?.cancel() },
            onSend: { [weak self] in self?.send() }
        )
        let host = UIHostingController(rootView: root)
        addChild(host)
        host.view.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(host.view)
        NSLayoutConstraint.activate([
            host.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            host.view.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            host.view.topAnchor.constraint(equalTo: view.topAnchor),
            host.view.bottomAnchor.constraint(equalTo: view.bottomAnchor)
        ])
        host.didMove(toParent: self)
        self.host = host

        loadPayload()
    }

    private func loadPayload() {
        guard let items = extensionContext?.inputItems as? [NSExtensionItem] else { return }
        let providers = items.flatMap { $0.attachments ?? [] }

        if let provider = providers.first(where: {
            $0.hasItemConformingToTypeIdentifier(UTType.url.identifier)
        }) {
            provider.loadItem(forTypeIdentifier: UTType.url.identifier, options: nil) { [weak self] item, _ in
                let url: URL?
                if let value = item as? URL {
                    url = value
                } else if let value = item as? NSURL {
                    url = value as URL
                } else if let data = item as? Data {
                    url = URL(dataRepresentation: data, relativeTo: nil)
                } else {
                    url = nil
                }

                Task { @MainActor in
                    self?.model.update(SharePayload(url: url, text: self?.model.payload.text))
                }
            }
        }

        if let provider = providers.first(where: {
            $0.hasItemConformingToTypeIdentifier(UTType.plainText.identifier)
        }) {
            provider.loadItem(forTypeIdentifier: UTType.plainText.identifier, options: nil) { [weak self] item, _ in
                let text = item as? String

                Task { @MainActor in
                    self?.model.update(SharePayload(url: self?.model.payload.url, text: text))
                }
            }
        }
    }

    private func send() {
        Task { @MainActor in
            model.state = .sending
            do {
                try await model.send()
                extensionContext?.completeRequest(returningItems: nil)
            } catch {
                model.state = .failed(error.localizedDescription)
            }
        }
    }

    private func cancel() {
        extensionContext?.cancelRequest(withError: NSError(domain: "RestaurantPull", code: 0))
    }
}
