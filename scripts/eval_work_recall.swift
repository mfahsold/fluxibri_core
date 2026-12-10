// Local, synthetic German dossier recall panel for Apple Natural Language.
// xcrun swiftc -O scripts/eval_work_recall.swift -o /tmp/eval-work-recall
// /tmp/eval-work-recall
import Foundation
import NaturalLanguage


let dossiers = [
    "pv": "Erstelle einen Bericht über die Einspeisevergütung für neue Photovoltaikanlagen in Deutschland.",
    "balkon": "Recherchiere aktuelle Meldepflichten und Leistungsgrenzen für Balkonkraftwerke in Mietwohnungen.",
    "akku": "Erstelle ein Dossier zum Nachrüsten eines Batteriespeichers für unsere Solaranlage.",
    "auto": "Vergleiche aktuelle bidirektionale Wallboxen zum Entladen von Elektroautos ins Hausnetz.",
    "waerme": "Recherchiere, ob sich eine Luft-Wasser-Wärmepumpe im schlecht gedämmten Altbau lohnt.",
    "solarthermie": "Vergleiche Fördermöglichkeiten für Solarthermie zur Warmwasserbereitung im Eigenheim.",
    "stromtarif": "Vergleiche dynamische Stromtarife mit stündlicher Preisbindung für Haushalte.",
    "abschlag": "Prüfe, wie wir die monatlichen Abschlagszahlungen für Strom senken können.",
    "reise": "Recherchiere Nachtzugverbindungen von Hamburg nach Wien für die Osterferien.",
    "fahrrad": "Sammle Quellen zu sicheren Fahrradwegen in Hamburg für die tägliche Fahrt zur Schule.",
    "sensor": "Vergleiche Feuchtigkeitssensoren zur Überwachung des Kellers bei Wassereintritt.",
    "versicherung": "Recherchiere, ob die Wohngebäudeversicherung Schäden durch Starkregen und Rückstau deckt.",
    "internet": "Vergleiche Glasfaserangebote für den Hausanschluss und die anfallenden Installationskosten.",
    "dach": "Untersuche die Kosten und Genehmigungen für eine Dachbegrünung auf der Garage.",
    "fusion": "Recherchiere den aktuellen Stand des Fusionsreaktors ITER in Frankreich.",
    "fusion-welt": "Erstelle ein Dossier zum weltweiten Stand kommerzieller Fusionskraftwerke.",
]

struct Query {
    let text: String
    let answer: String?
    let group: String

    init(_ text: String, _ answer: String?, _ group: String) {
        self.text = text
        self.answer = answer
        self.group = group
    }
}

let queries = [
    Query("Einspeisevergütung für Photovoltaik", "pv", "overlap"),
    Query("Meldepflicht Balkonkraftwerke in einer Mietwohnung", "balkon", "overlap"),
    Query("Batteriespeicher für die Solaranlage", "akku", "overlap"),
    Query("Wärmepumpe im Altbau", "waerme", "overlap"),
    Query("Nachtzug von Hamburg nach Wien", "reise", "overlap"),
    Query("Wohngebäudeversicherung bei Starkregen", "versicherung", "overlap"),
    Query("Dach begrünen auf der Garage", "dach", "overlap"),
    Query("ITER in Frankreich", "fusion", "overlap"),
    Query("Wie viel kriegen wir für Solarstrom, den wir nicht selber verbrauchen?", "pv", "paraphrase"),
    Query("Kleine Paneele am Geländer als Mieter anmelden", "balkon", "paraphrase"),
    Query("Eigenen Sonnenstrom für abends aufbewahren", "akku", "paraphrase"),
    Query("Den Akku des Wagens nachts als Stromquelle für die eigenen vier Wände nutzen", "auto", "paraphrase"),
    Query("Mit Energie aus der kalten Außenluft heizen, obwohl die Wände kaum isoliert sind", "waerme", "paraphrase"),
    Query("Staatliche Zuschüsse für Kollektoren, die Duschwasser erwärmen", "solarthermie", "paraphrase"),
    Query("Verträge, bei denen der Börsenpreis jede Stunde auf die Rechnung durchschlägt", "stromtarif", "paraphrase"),
    Query("Die monatliche Vorauszahlung an den Energieversorger reduzieren", "abschlag", "paraphrase"),
    Query("Im Schlafwagen von der Elbe in die österreichische Hauptstadt", "reise", "paraphrase"),
    Query("Ob Kinder mit dem Rad gefahrlos zum Unterricht kommen", "fahrrad", "paraphrase"),
    Query("Alarmgeber für eine Überschwemmung im Untergeschoss", "sensor", "paraphrase"),
    Query("Zahlt die Police, wenn bei heftigem Regen der Gully überläuft?", "versicherung", "paraphrase"),
    Query("Was schnelles Internet über eine optische Leitung bis ins Gebäude kostet", "internet", "paraphrase"),
    Query("Pflanzen auf das Flachdach vom Autostellplatz setzen", "dach", "paraphrase"),
    Query("Das Projekt zur Kernverschmelzung bei Cadarache", "fusion", "paraphrase"),
    Query("Wann Unternehmen rund um den Globus mit Kernverschmelzung Elektrizität verkaufen können", "fusion-welt", "paraphrase"),
    Query("Strom", nil, "ambiguous"),
    Query("Fotos und Infos zur Anlage", nil, "ambiguous"),
    Query("Keller bei Überschwemmung", nil, "ambiguous"),
    Query("der Bericht über Kernfusion", nil, "ambiguous"),
    Query("Kosten des Stroms", nil, "ambiguous"),
    Query("Sauerteigbrot backen", nil, "out-of-catalog"),
    Query("Steuererklärung für Rentner", nil, "out-of-catalog"),
    Query("Unterlagen zum Reifendruck", nil, "out-of-catalog"),
    Query("Abfahrtszeiten der Fähre nach Malmö", nil, "out-of-catalog"),
]

let ignored = Set("""
    am an bei das dem den der die eine einem einen einer ein es für im in mit nach ob sich über
    und von vor wir zu zum zur aktuell aktuelle aktuellen bericht dossier erstelle recherchiere
    sammle untersuche vergleiche prüfe
    """.split(whereSeparator: \.isWhitespace).map(String.init))
func terms(_ text: String) -> Set<String> {
    Set(text.lowercased().split { !$0.isLetter && !$0.isNumber }.map(String.init))
        .subtracting(ignored)
}
func lexical(_ a: Set<String>, _ b: Set<String>) -> Double {
    let hits = a.intersection(b).count
    return a.isEmpty || b.isEmpty ? 0 : Double(hits) / sqrt(Double(a.count * b.count))
}
func normalize(_ vector: [Double]) -> [Double] {
    let norm = sqrt(vector.reduce(0) { $0 + $1 * $1 })
    return vector.map { $0 / norm }
}
func cosine(_ a: [Double], _ b: [Double]) -> Double {
    zip(a, b).reduce(0) { $0 + $1.0 * $1.1 }
}
func milliseconds(since start: TimeInterval) -> Double {
    (ProcessInfo.processInfo.systemUptime - start) * 1000
}

func evaluate(_ name: String, scores: (String) -> [Double],
              floor: Double = 0, margin: Double = 0) {
    let documents = dossiers.sorted { $0.key < $1.key }
    let results = queries.map { query in
        let values = scores(query.text)
        let sorted = values.indices.sorted { values[$0] > values[$1] }
        let top = sorted[0]
        let accepted = values[top] > floor && values[top] - values[sorted[1]] > margin
        let found = query.answer == documents[top].key && values[top] > 0
        return (group: query.group, found: found, accepted: accepted)
    }
    print(name)
    for group in ["overlap", "paraphrase", "ambiguous", "out-of-catalog"] {
        let cases = results.filter { $0.group == group }
        let found = cases.filter { $0.found }.count
        let correct = cases.filter { $0.found && $0.accepted }.count
        let wrong = cases.filter { !$0.found && $0.accepted }.count
        let withheld = cases.count - correct - wrong
        print("  \(group) n=\(cases.count), rawTop1=\(found), correctAccepted=\(correct), "
              + "falseAccepted=\(wrong), withheld=\(withheld)")
    }
}

let inverted = dossiers.sorted { $0.key < $1.key }.map { terms($0.value) }
let wordsScoring = { (query: String) -> [Double] in
    let words = terms(query)
    return inverted.map { lexical(words, $0) }
}
evaluate("lexical", scores: wordsScoring)

func vectorModel(_ name: String, loadMs: Double, vectorize: @escaping (String) -> [Double]) {
    // An illustrative threshold pair. The panel does not calibrate it.
    let floor = 0.50
    let margin = 0.07
    let indexStart = ProcessInfo.processInfo.systemUptime
    let index = dossiers.sorted { $0.key < $1.key }.map { vectorize($0.value) }
    let indexMs = milliseconds(since: indexStart)
    let semantic = { (text: String) -> [Double] in
        let vector = vectorize(text)
        return index.map { cosine($0, vector) }
    }
    let latencies = (0..<8).flatMap { _ in queries.map { query -> Double in
        let start = ProcessInfo.processInfo.systemUptime
        _ = semantic(query.text).sorted(by: >)
        return milliseconds(since: start)
    } }.sorted()
    print(String(format: "%@ | setup %.1f ms | embed %d dossiers %.1f ms | warm recall p50 %.2f ms p95 %.2f ms",
                 name, loadMs, index.count, indexMs, latencies[latencies.count / 2],
                 latencies[latencies.count * 95 / 100]))
    evaluate(name, scores: semantic, floor: floor, margin: margin)
    let fallback = { (query: String) -> [Double] in
        let lexicalScores = wordsScoring(query)
        let order = lexicalScores.sorted(by: >)
        if order[0] > 0 && order[0] > order[1] {
            // Lexical choices outrank any accepted semantic fallback.
            return lexicalScores.map { $0 == order[0] ? 2 : 0 }
        }
        let scores = semantic(query)
        let semOrder = scores.sorted(by: >)
        return semOrder[0] > floor && semOrder[0] - semOrder[1] > margin ? scores : .init(repeating: 0, count: scores.count)
    }
    evaluate("lexical + \(name) fallback", scores: fallback)
}

let start = ProcessInfo.processInfo.systemUptime
if let sentence = NLEmbedding.sentenceEmbedding(for: .german) {
    vectorModel("sentence German r\(sentence.revision) (\(sentence.dimension)d)", loadMs: milliseconds(since: start),
                vectorize: { normalize(sentence.vector(for: $0)!) })
} else {
    print("No installed German sentence embedding")
}

if #available(macOS 14.0, *) {
    let start = ProcessInfo.processInfo.systemUptime
    if let contextual = NLContextualEmbedding(language: .german), contextual.hasAvailableAssets {
        try contextual.load()
        vectorModel("contextual pooled German r\(contextual.revision) (\(contextual.dimension)d)", loadMs: milliseconds(since: start),
                    vectorize: { text in
            let result = try! contextual.embeddingResult(for: text, language: .german)
            var pooled = [Double](repeating: 0, count: contextual.dimension)
            result.enumerateTokenVectors(in: text.startIndex..<text.endIndex) { vector, span in
                if text[span].contains(where: { $0.isLetter || $0.isNumber }) {
                    for i in vector.indices { pooled[i] += vector[i] }
                }
                return true
            }
            return normalize(pooled)
        })
    } else {
        print("No installed contextual embedding assets")
    }
}
