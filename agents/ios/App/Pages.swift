import Bridge
import SwiftUI
import WebKit

/// The child's pages, the same as on a Windows computer (agents/windows/ui). They and the games are
/// answered by the agent inside the app; nothing listens on the network.
struct Pages: UIViewRepresentable {
    let address: URL?
    let onSetup: () -> Void

    func makeCoordinator() -> Answers { Answers() }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.setURLSchemeHandler(context.coordinator, forURLScheme: BridgeScheme)
        config.userContentController.add(context.coordinator, name: "app")
        config.allowsInlineMediaPlayback = true
        config.mediaTypesRequiringUserActionForPlayback = []
        let view = WKWebView(frame: .zero, configuration: config)
        view.navigationDelegate = context.coordinator
        view.isOpaque = false
        view.backgroundColor = UIColor(named: "Page")?.resolvedColor(with: UITraitCollection(userInterfaceStyle: .dark)) // the pages are dark
        view.scrollView.contentInsetAdjustmentBehavior = .never
        #if DEBUG
        view.isInspectable = true
        #endif
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {
        context.coordinator.onSetup = onSetup
        if let address, address != context.coordinator.shown {
            context.coordinator.shown = address
            view.load(URLRequest(url: address))
        }
    }

    final class Answers: NSObject, WKURLSchemeHandler, WKScriptMessageHandler, WKNavigationDelegate {
        var shown: URL?
        var onSetup: () -> Void = {}
        private var open = Set<ObjectIdentifier>()

        func webView(_ webView: WKWebView, start task: WKURLSchemeTask) {
            guard let agent = Model.shared.agent, let url = task.request.url else { return task.didFailWithError(URLError(.cancelled)) }
            let id = ObjectIdentifier(task), method = task.request.httpMethod ?? "GET"
            let headers = (try? JSONEncoder().encode(task.request.allHTTPHeaderFields ?? [:])).map { String(decoding: $0, as: UTF8.self) } ?? "{}"
            let body = task.request.httpBody ?? task.request.httpBodyStream.map(Self.all)
            open.insert(id)
            // A page waits up to half a minute for news, so this can't hold the main thread.
            DispatchQueue.global(qos: .userInitiated).async {
                let answer = Result { try agent.serve(method, address: url.absoluteString, headers: headers, body: body) }
                DispatchQueue.main.async {
                    guard self.open.remove(id) != nil else { return } // stopped meanwhile; answering then is an error
                    switch answer {
                    case .success(let r):
                        let fields = try? JSONDecoder().decode([String: String].self, from: Data(r.headers.utf8))
                        task.didReceive(HTTPURLResponse(url: url, statusCode: r.status, httpVersion: "HTTP/1.1", headerFields: fields)!)
                        task.didReceive(r.body ?? Data())
                        task.didFinish()
                    case .failure(let error): task.didFailWithError(error)
                    }
                }
            }
        }

        func webView(_ webView: WKWebView, stop task: WKURLSchemeTask) { open.remove(ObjectIdentifier(task)) }

        private static func all(_ stream: InputStream) -> Data {
            stream.open()
            defer { stream.close() }
            var out = Data(), part = [UInt8](repeating: 0, count: 16 << 10)
            while case let n = stream.read(&part, maxLength: part.count), n > 0 { out.append(contentsOf: part[..<n]) }
            return out
        }

        /// Only our own page may ask, not a game in it.
        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            if message.frameInfo.isMainFrame, message.body as? String == "setup" { onSetup() }
        }

        /// Nothing else is ever shown here.
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            let scheme = action.request.url?.scheme
            decisionHandler(scheme == BridgeScheme || (scheme == "about" && action.targetFrame?.isMainFrame == false) ? .allow : .cancel)
        }

        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { webView.reload() }
    }
}
