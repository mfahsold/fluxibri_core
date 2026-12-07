import QtQuick
import Quickshell
import qs.Commons
import qs.Ui
import qs.Widgets
import "Model.js" as Model

Panel {
  id: root
  moduleName: "org.fluxibri.power"
  manageIpc: false

  property var anchorItem: null
  property var hostWidget: null
  property var gateModel: hostWidget ? hostWidget.model : null
  property string gateError: hostWidget ? hostWidget.error : ""

  function open()  { root.controller.show() }
  function close() { root.controller.hide() }

  KeyboardPanel {
    id: panel
    anchorItem: root.anchorItem
    owner: root.hostWidget || root
    bar: root.bar
    contentWidth: panel.fittedContentWidth(Style.space(320))
    contentHeight: panel.fittedContentHeight(content.implicitHeight)

    PanelKeyCatcher {
      id: keyCatcher
      anchors.fill: parent
      onCloseRequested: root.close()

      Column {
        id: content
        width: parent.width
        spacing: Style.space(8)

        Repeater {
          model: root.gateError !== ""
            ? [["Gate", root.gateError]]
            : (root.gateModel ? [
                ["Entscheidung", root.gateModel.allowed ? "Fenster offen — " + root.gateModel.tier + " (" + root.gateModel.model + ")" : "zu — " + root.gateModel.reason],
                ["Überschuss", root.gateModel.surplus + " W" + (root.gateModel.stale ? " (Signal alt!" : "") + ")"],
                ["Fenster", root.gateModel.allowed ? "läuft jetzt" : Model.windowText(root.gateModel) + " · " + Model.lenText(root.gateModel)],
                ["Ledger", Model.ledgerText(root.gateModel)],
                ["Klasse", root.gateModel.jobClass],
                ["Voice", root.gateModel.voice ? (root.gateModel.voice.allowed ? "bewilligt (" + root.gateModel.voice.seconds + " s)" : "zu: " + root.gateModel.voice.reason) : "kein Kanal"]
              ] : [])

          Row {
            width: parent.width
            spacing: Style.space(12)
            Text { width: Style.space(110); text: modelData[0]; color: Colors.normalDesc }
            Text { width: parent.width - 122 - Style.space(12); wrapMode: Text.WordWrap;
                   text: modelData[1]; color: Colors.primaryText }
          }
        }

        Text {
          visible: root.gateModel === null && root.gateError === ""
          text: "noch keine Antwort vom Gate"
          color: Colors.normalDesc
        }
      }
    }
  }
}
