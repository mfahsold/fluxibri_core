import QtQuick
import QtQuick.Shapes
import Quickshell
import qs.Commons
import qs.Ui
import qs.Services
import qs.Widgets
import "Model.js" as Model

BarWidget {
  id: root
  moduleName: "org.fluxibri.power"

  property string gateUrl: (IConfigHandler && IConfigHandler.config)
    ? (IConfigHandler.config["org.fluxibri.power"] || {}).gateUrl || "http://127.0.0.1:8091"
    : "http://127.0.0.1:8091"
  property var model: null
  property string error: ""

  readonly property bool opened: panelLoader.item ? panelLoader.item.opened === true : false

  function open()  { if (panelLoader.item) panelLoader.item.open() }
  function close() { if (panelLoader.item) panelLoader.item.close() }
  function toggle() { if (panelLoader.item) panelLoader.item.toggle() }
  function injectPanel() {
    if (!panelLoader.item) return
    panelLoader.item.bar = root.bar
    panelLoader.item.anchorItem = button
    panelLoader.item.hostWidget = root
  }
  onBarChanged: injectPanel()

  function poll() {
    var x = new XMLHttpRequest()
    x.open("GET", root.gateUrl + "/power", true)
    x.timeout = 2000
    x.onreadystatechange = function() {
      if (x.readyState !== XMLHttpRequest.DONE) return
      if (x.status === 200) {
        try { root.model = Model.parse(JSON.parse(x.responseText)); root.error = "" }
        catch (e) { root.error = "gate antwortet nicht lesbar" }
      } else if (x.status === 0) {
        root.error = "gate nicht erreichbar"
      }
    }
    x.send()
  }

  Timer {
    id: poller
    running: true
    repeat: true
    interval: (IConfigHandler && IConfigHandler.config
      ? (IConfigHandler.config["org.fluxibri.power"] || {}).refreshIntervalSec || 3 : 3) * 1000
    triggeredOnStart: true
    onTriggered: root.poll()
  }

  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  DltrButton {
    id: button
    anchors.fill: parent
    padding: 0
    onClicked: root.toggle()

    Row {
      spacing: Style.space(6)
      Rectangle {
        radius: width
        width: Style.spacing.medium
        height: width
        anchors.verticalCenter: parent.verticalCenter
        color: root.error !== "" || (root.model && root.model.stale)
          ? Material.color(Material.Grey)
          : (root.model && root.model.allowed ? Material.color(Material.Green) : Material.color(Material.Red))
      }
      Text {
        anchors.verticalCenter: parent.verticalCenter
        text: root.error !== "" ? "??" : Model.shortLabel(root.model)
        color: Colors.primaryText
        font.pixelSize: Font_size.regular
      }
    }
  }

  Loader {
    id: panelLoader
    active: true
    source: Qt.resolvedUrl("Panel.qml")
    visible: false
    onLoaded: { root.injectPanel(); Qt.callLater(root.injectPanel) }
  }
}
