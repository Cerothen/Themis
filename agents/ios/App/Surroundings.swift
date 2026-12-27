import AVFAudio
import CoreBluetooth
import CoreLocation
import Network
import NetworkExtension
import UIKit

/// What is around this device, for policies with triggers. The agent asks from a thread of its own
/// and waits for the answer.
final class Surroundings: NSObject, CLLocationManagerDelegate, CBCentralManagerDelegate, @unchecked Sendable {
    private struct Nearby: Codable { var name: String; var address = ""; var paired = false; var connected = false }
    private struct Around: Encodable { var connected: [Nearby] = []; var wifi: Nearby?; var charging = false; var offline = false }

    private let lock = NSLock()
    private let queue = DispatchQueue(label: "surroundings")
    private let monitor = NWPathMonitor()
    private var offline = false
    private var location: CLLocationManager?
    private var central: CBCentralManager?
    private var found: [UUID: Nearby] = [:]
    private var wanted: Set<String> = []
    private var enough: DispatchSemaphore?
    private var ready: DispatchSemaphore?

    override init() {
        super.init()
        monitor.pathUpdateHandler = { [weak self] path in self?.lock.withLock { self?.offline = path.status != .satisfied } }
        monitor.start(queue: queue)
    }

    func around(_ kinds: [String]) -> String {
        var out = Around()
        if kinds.contains("charging") {
            let state = DispatchQueue.main.sync { MainActor.assumeIsolated { UIDevice.current.batteryState } }
            out.charging = state == .charging || state == .full
        }
        out.offline = kinds.contains("no_internet") && lock.withLock { offline }
        if kinds.contains(where: { $0.hasPrefix("bluetooth") }) {
            // Only what plays the sound is told, and only by its name.
            let ports: [AVAudioSession.Port] = [.bluetoothA2DP, .bluetoothHFP, .bluetoothLE, .carAudio]
            out.connected = AVAudioSession.sharedInstance().currentRoute.outputs.filter { ports.contains($0.portType) }.map { Nearby(name: $0.portName, paired: true, connected: true) }
        }
        if kinds.contains(where: { $0.hasPrefix("wifi") }) { out.wifi = network() }
        return json(out)
    }

    private func network() -> Nearby? {
        DispatchQueue.main.sync {
            if location == nil {
                location = CLLocationManager()
                location?.delegate = self
            }
            if location?.authorizationStatus == .notDetermined { location?.requestWhenInUseAuthorization() }
        }
        let done = DispatchSemaphore(value: 0)
        let answer = Box<Nearby?>(nil)
        NEHotspotNetwork.fetchCurrent { n in
            answer.value = n.map { Nearby(name: $0.ssid, address: Self.address($0.bssid), connected: true) }
            done.signal()
        }
        return done.wait(timeout: .now() + 2) == .success ? answer.value : nil
    }

    /// iOS leaves out the zeros at the start of each part.
    private static func address(_ s: String) -> String {
        s.split(separator: ":").map { ($0.count == 1 ? "0" : "") + $0.uppercased() }.joined(separator: ":")
    }

    func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {}

    /// Bluetooth LE devices that announce one of these names; all that have a name without any. Empty
    /// when Bluetooth can't be used.
    func search(_ names: [String]) -> String {
        let enough = DispatchSemaphore(value: 0), ready = DispatchSemaphore(value: 0)
        let central = lock.withLock {
            (found, wanted) = ([:], Set(names.map(Self.plain)))
            (self.enough, self.ready) = (enough, ready)
            let c = self.central ?? CBCentralManager(delegate: self, queue: queue)
            self.central = c
            return c
        }
        if central.state != .poweredOn { _ = ready.wait(timeout: .now() + 2) }
        guard central.state == .poweredOn else { return "" }
        central.scanForPeripherals(withServices: nil)
        _ = enough.wait(timeout: .now() + (names.isEmpty ? 10 : 5))
        central.stopScan()
        return json(lock.withLock { found.values.sorted { $0.name < $1.name } })
    }

    func centralManagerDidUpdateState(_ central: CBCentralManager) { _ = lock.withLock { ready }?.signal() }

    func centralManager(_ central: CBCentralManager, didDiscover device: CBPeripheral, advertisementData data: [String: Any], rssi: NSNumber) {
        guard let name = data[CBAdvertisementDataLocalNameKey] as? String ?? device.name, !name.isEmpty else { return }
        lock.withLock {
            guard wanted.isEmpty || wanted.contains(Self.plain(name)) else { return }
            found[device.identifier] = Nearby(name: name)
            if !wanted.isEmpty { enough?.signal() }
        }
    }

    private static func plain(_ name: String) -> String { name.trimmingCharacters(in: .whitespaces).lowercased() }

    private func json(_ value: some Encodable) -> String { (try? JSONEncoder().encode(value)).map { String(decoding: $0, as: UTF8.self) } ?? "" }
}

private final class Box<T>: @unchecked Sendable {
    var value: T
    init(_ value: T) { self.value = value }
}
