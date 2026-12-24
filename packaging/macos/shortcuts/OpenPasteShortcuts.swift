// OpenPaste's actions in the Shortcuts app. macOS finds App Intents only in
// compiled Swift, so this small library declares them; what they do is in
// internal/app/shortcuts.go, which answers one JSON request with one reply.
import AppIntents
import CoreTransferable
import Foundation
import UniformTypeIdentifiers

public typealias Handler = @convention(c) (UnsafePointer<CChar>) -> UnsafeMutablePointer<CChar>?

// Set once, before the app runs and any action can.
nonisolated(unsafe) private var handler: Handler?

@_cdecl("openpaste_set_shortcuts_handler")
public func setShortcutsHandler(_ new: @escaping Handler) { handler = new }

private struct Request: Encodable {
  var action: String
  var text: String?
  var count: Int?
  var clips: [String]?
  var collection: String?
}

private struct Reply: Decodable {
  struct Clip: Decodable {
    var id, title, text, kind, app: String
    var copiedAt: Double
  }
  struct Collection: Decodable { var id, name: String }
  var clips: [Clip]?
  var collections: [Collection]?
  var image: Data?
  var error: String?
}

private enum ShortcutError: Error, CustomLocalizedStringResourceConvertible {
  case failed(String)
  var localizedStringResource: LocalizedStringResource {
    switch self {
    case .failed(let why): "OpenPaste could not do this: \(why)"
    }
  }
}

private func ask(_ request: Request) throws -> Reply {
  let json = String(decoding: try JSONEncoder().encode(request), as: UTF8.self)
  guard let answer = json.withCString({ handler?($0) }) else { throw ShortcutError.failed("no answer") }
  defer { free(answer) }
  let reply = try JSONDecoder().decode(Reply.self, from: Data(bytes: answer, count: strlen(answer)))
  if let error = reply.error { throw ShortcutError.failed(error) }
  return reply
}

enum ClipKind: String, AppEnum {
  case text, richText = "rich_text", link, image, file, color
  static let typeDisplayRepresentation: TypeDisplayRepresentation = "Kind"
  static let caseDisplayRepresentations: [ClipKind: DisplayRepresentation] = [
    .text: "Text", .richText: "Rich Text", .link: "Link", .image: "Image", .file: "File", .color: "Color",
  ]
}

struct ClipEntity: AppEntity {
  static let typeDisplayRepresentation: TypeDisplayRepresentation = "Clip"
  static let defaultQuery = ClipQuery()

  let id: String
  @Property(title: "Title") var title: String
  @Property(title: "Text") var text: String
  @Property(title: "Kind") var kind: ClipKind
  @Property(title: "App") var app: String
  @Property(title: "Copied At") var copiedAt: Date

  var displayRepresentation: DisplayRepresentation {
    let shown = title.isEmpty ? String(text.prefix(80)) : title
    return DisplayRepresentation(title: "\(shown)", subtitle: "\(app)")
  }

  fileprivate init(_ clip: Reply.Clip) {
    id = clip.id
    title = clip.title
    text = clip.text
    kind = ClipKind(rawValue: clip.kind) ?? .text
    app = clip.app
    copiedAt = Date(timeIntervalSince1970: clip.copiedAt)
  }
}

extension ClipEntity: Transferable {
  static var transferRepresentation: some TransferRepresentation {
    DataRepresentation(exportedContentType: .png) { clip in
      try ask(Request(action: "image", clips: [clip.id])).image ?? Data()
    }
    .exportingCondition { $0.kind == .image }
    ProxyRepresentation(exporting: \.text)
  }
}

private func clips(_ request: Request) throws -> [ClipEntity] {
  try ask(request).clips?.map(ClipEntity.init) ?? []
}

struct ClipQuery: EntityStringQuery {
  func entities(for ids: [String]) async throws -> [ClipEntity] {
    try clips(Request(action: "clips", clips: ids))
  }
  func entities(matching text: String) async throws -> [ClipEntity] {
    try clips(Request(action: "search", text: text, count: 20))
  }
  func suggestedEntities() async throws -> [ClipEntity] {
    try clips(Request(action: "recent", count: 20))
  }
}

struct CollectionEntity: AppEntity {
  static let typeDisplayRepresentation: TypeDisplayRepresentation = "Collection"
  static let defaultQuery = CollectionQuery()
  let id: String
  let name: String
  var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(name)") }
}

struct CollectionQuery: EntityQuery {
  func entities(for ids: [String]) async throws -> [CollectionEntity] {
    try await suggestedEntities().filter { ids.contains($0.id) }
  }
  func suggestedEntities() async throws -> [CollectionEntity] {
    try ask(Request(action: "collections")).collections?.map { CollectionEntity(id: $0.id, name: $0.name) } ?? []
  }
}

struct GetRecentClips: AppIntent {
  static let title: LocalizedStringResource = "Get Recent Clips"
  static let description = IntentDescription("Gets what you copied last, newest first.")
  @Parameter(title: "Number of Clips", default: 1, inclusiveRange: (1, 100)) var count: Int
  static var parameterSummary: some ParameterSummary { Summary("Get the last \(\.$count) clips") }

  func perform() async throws -> some IntentResult & ReturnsValue<[ClipEntity]> {
    .result(value: try clips(Request(action: "recent", count: count)))
  }
}

struct SearchClips: AppIntent {
  static let title: LocalizedStringResource = "Search Clips"
  static let description = IntentDescription("Searches your history and collections, newest first.")
  @Parameter(title: "Text") var text: String
  @Parameter(title: "Limit", default: 10, inclusiveRange: (1, 100)) var count: Int
  static var parameterSummary: some ParameterSummary {
    Summary("Search clips for \(\.$text)") { \.$count }
  }

  func perform() async throws -> some IntentResult & ReturnsValue<[ClipEntity]> {
    .result(value: try clips(Request(action: "search", text: text, count: count)))
  }
}

struct CreateTextClip: AppIntent {
  static let title: LocalizedStringResource = "Create Text Clip"
  static let description = IntentDescription("Saves text as a new clip.")
  @Parameter(title: "Text", inputOptions: String.IntentInputOptions(multiline: true)) var text: String
  @Parameter(title: "Collection") var collection: CollectionEntity?
  static var parameterSummary: some ParameterSummary {
    Summary("Create a clip from \(\.$text)") { \.$collection }
  }

  func perform() async throws -> some IntentResult {
    _ = try ask(Request(action: "create", text: text, collection: collection?.id))
    return .result()
  }
}

struct AddToCollection: AppIntent {
  static let title: LocalizedStringResource = "Add to Collection"
  static let description = IntentDescription("Puts clips in a collection. They stay in your history too.")
  @Parameter(title: "Clips") var clips: [ClipEntity]
  @Parameter(title: "Collection") var collection: CollectionEntity
  static var parameterSummary: some ParameterSummary { Summary("Add \(\.$clips) to \(\.$collection)") }

  func perform() async throws -> some IntentResult {
    _ = try ask(Request(action: "add", clips: clips.map(\.id), collection: collection.id))
    return .result()
  }
}
