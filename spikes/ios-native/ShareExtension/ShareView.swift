import SwiftUI
import ShareCore

struct ShareView: View {
    @ObservedObject var model: ShareViewModel
    let onCancel: () -> Void
    let onSend: () -> Void

    var body: some View {
        NavigationStack {
            Form {
                Section("Shared link") {
                    Text(model.payload.url?.absoluteString ?? "No link found")
                        .font(.footnote)
                        .textSelection(.enabled)
                }

                if let text = model.payload.normalizedText {
                    Section("Shared text") {
                        Text(text)
                            .font(.footnote)
                    }
                }

                Section {
                    Button(action: onSend) {
                        HStack {
                            Spacer()
                            Text(model.state == .sending ? "Sending..." : "Send")
                            Spacer()
                        }
                    }
                    .disabled(!model.payload.hasContent || model.state == .sending)
                } footer: {
                    footer
                }
            }
            .navigationTitle("Restaurant Pull")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", action: onCancel)
                }
            }
        }
    }

    @ViewBuilder
    private var footer: some View {
        switch model.state {
        case .sent:
            Text("Sent. You can close this sheet.")
        case .failed(let message):
            Text("Failed: \(message)")
                .foregroundStyle(.red)
        default:
            Text("Posts the shared link to the spike endpoint.")
        }
    }
}
