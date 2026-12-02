import SwiftUI

struct ContentView: View {
    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "fork.knife.circle")
                .font(.system(size: 56))

            Text("Restaurant Pull")
                .font(.title.bold())

            Text("Delivery spike")
                .font(.headline)
                .foregroundStyle(.secondary)

            Text("Share an Instagram post to this app to test the custom share extension.")
                .font(.footnote)
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
                .padding(.horizontal, 32)
        }
        .padding()
    }
}
