//! Native display of bounded, already geocoded map geometry from sessiond.

use crate::session::Result;
use crate::views::{Canvas, button_width, description, label, rect, string, symbol};
use objc2::rc::Retained;
use objc2::runtime::ProtocolObject;
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::{NSNotification, NSObject, NSObjectProtocol, NSPoint, NSRect, NSSize};
use serde_json::{Value, json};
use std::cell::{Cell, RefCell};
use std::path::Path;
use std::sync::Arc;
use std::time::Duration;

const MAX_PLACES: usize = 3;
const MAX_NAME: usize = 160;
const MAX_FEATURES: usize = 3_000;
const MAX_POINTS: usize = 32_000;
const WINDOW_WIDTH: f64 = 740.0;
const WINDOW_HEIGHT: f64 = 570.0;
const HORIZONTAL_MARGIN: f64 = 16.0;
const TOP: f64 = 51.0;
const FOOTER: f64 = 36.0;
const EXCERPT_MAP_HEIGHT: f64 = 122.0;
const EXCERPT_HEIGHT: f64 = EXCERPT_MAP_HEIGHT + 31.0;

pub fn command(text: &str) -> Option<&str> {
    let tail = text.get(4..).filter(|_| {
        text.get(..4)
            .is_some_and(|head| head.eq_ignore_ascii_case("/map"))
    })?;
    (tail.is_empty() || tail.starts_with(char::is_whitespace)).then(|| tail.trim())
}

pub fn command_places(text: &str) -> Result<Vec<String>> {
    places(
        text.split(';')
            .map(str::trim)
            .filter(|name| !name.is_empty()),
    )
}

pub fn request(socket: &Path, places: Vec<String>) -> Result<Arc<Scene>> {
    let value = crate::session::call(
        socket,
        "map.scene",
        json!({"places": places}),
        Some(Duration::from_secs(12)),
    )?;
    Scene::parse(&value).map(Arc::new)
}

fn places<'a>(names: impl IntoIterator<Item = &'a str>) -> Result<Vec<String>> {
    let names = names
        .into_iter()
        .take(MAX_PLACES + 1)
        .map(str::to_owned)
        .collect::<Vec<_>>();
    if names.is_empty() || names.len() > MAX_PLACES {
        return Err("Name up to three places. Separate places with a semicolon.".into());
    }
    if names.iter().any(|name| {
        name.trim().is_empty()
            || name.chars().count() > MAX_NAME
            || name.chars().any(char::is_control)
    }) {
        return Err("Choose short place names without line breaks.".into());
    }
    Ok(names)
}

pub fn answer_places(value: &Value) -> Option<Vec<String>> {
    let names = value
        .as_array()?
        .iter()
        .map(Value::as_str)
        .collect::<Option<Vec<_>>>()?;
    places(names).ok()
}

enum MapAction {
    OpenScene(Arc<Scene>),
    ResolvePlaces(Vec<String>),
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = MapAction]
    struct MapButton;

    impl MapButton {
        #[unsafe(method(openMap:))]
        fn open_map(&self, _: &NSButton) {
            match self.ivars() {
                MapAction::OpenScene(scene) => crate::show_map(scene.clone()),
                MapAction::ResolvePlaces(places) => crate::open_map(places.clone()),
            }
        }
    }
);

impl MapButton {
    fn new(scene: Arc<Scene>, mtm: MainThreadMarker) -> Retained<Self> {
        let hint = format!("Open interactive 3D map for {}", scene.label);
        Self::with_action(MapAction::OpenScene(scene), &hint, mtm)
    }

    fn with_action(action: MapAction, hint: &str, mtm: MainThreadMarker) -> Retained<Self> {
        let action: Retained<Self> = unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(action)), initWithFrame: NSRect::ZERO]
        };
        action.setTitle(&string("3D map"));
        action.setBezelStyle(NSBezelStyle::Push);
        symbol(&action, "map");
        description(&action, hint);
        action.setToolTip(Some(&string(hint)));
        unsafe {
            action.setTarget(Some(action.as_ref()));
            action.setAction(Some(sel!(openMap:)));
        }
        action
    }
}

pub fn places_button(value: &Value, mtm: MainThreadMarker) -> Option<Retained<NSButton>> {
    let names = answer_places(value)?;
    let hint = format!("Open 3D map for {}", names.join(", "));
    Some(Retained::into_super(MapButton::with_action(
        MapAction::ResolvePlaces(names),
        &hint,
        mtm,
    )))
}

pub struct MapExcerpt {
    pub view: Retained<Canvas>,
    #[cfg(debug_assertions)]
    action: Retained<MapButton>,
}

impl MapExcerpt {
    pub fn new(scene: Arc<Scene>, width: f64, mtm: MainThreadMarker) -> Self {
        let area = rect(0.0, 0.0, width, EXCERPT_MAP_HEIGHT);
        let view = Canvas::new(rect(0.0, 0.0, width, EXCERPT_HEIGHT), mtm);
        let credits = label(&scene.attribution, 10.0, false, mtm);
        credits.setTextColor(Some(&NSColor::secondaryLabelColor()));
        credits.setToolTip(Some(&string(&scene.attribution)));
        let action = MapButton::new(scene.clone(), mtm);
        let action_width = button_width(&action);
        let caption_width = (width - action_width - 8.0).max(0.0);
        credits.setFrame(rect(1.0, EXCERPT_MAP_HEIGHT + 5.0, caption_width, 13.0));
        if scene.estimated_heights {
            let estimate = label("Some building heights are estimated", 10.0, false, mtm);
            estimate.setTextColor(Some(&NSColor::secondaryLabelColor()));
            estimate.setFrame(rect(1.0, EXCERPT_MAP_HEIGHT + 17.0, caption_width, 13.0));
            view.addSubview(&estimate);
        }
        action.setFrame(rect(
            width - action_width,
            EXCERPT_MAP_HEIGHT + 3.0,
            action_width,
            28.0,
        ));
        view.addSubview(&MapCanvas::new(scene, Some(area), mtm));
        view.addSubview(&credits);
        view.addSubview(&action);
        Self {
            view,
            #[cfg(debug_assertions)]
            action,
        }
    }

    #[cfg(debug_assertions)]
    pub fn check(&self) -> Result<()> {
        crate::layout_check::fit_button(&self.action)?;
        if self.action.action() != Some(sel!(openMap:)) || !self.action.isEnabled() {
            return Err("The map excerpt has no active native map control.".into());
        }
        let mut pinned_map = false;
        for child in self.view.subviews().iter() {
            let frame = child.frame();
            if frame.min().x < 0.0
                || frame.max().x > self.view.bounds().size.width + 0.5
                || frame.min().y < 0.0
                || frame.max().y > EXCERPT_HEIGHT + 0.5
            {
                return Err("A map control is outside the visible excerpt bounds.".into());
            }
            if let Ok(canvas) = child.downcast::<MapCanvas>() {
                let viewport = canvas.viewport();
                pinned_map = canvas.ivars().pins.borrow().iter().any(|pin| {
                    let point = canvas.projector().project(pin.point, 0.0);
                    point.x > viewport.min().x
                        && point.x < viewport.max().x
                        && point.y > viewport.min().y
                        && point.y < viewport.max().y
                });
            }
        }
        if !pinned_map {
            return Err("The map excerpt has no visible location marker.".into());
        }
        Ok(())
    }
}

#[derive(Clone, Copy, PartialEq)]
enum Kind {
    Building,
    Water,
    Road,
    Park,
}

struct Feature {
    kind: Kind,
    points: Vec<[f64; 2]>,
    holes: Vec<Vec<[f64; 2]>>,
    center: [f64; 2],
    height: f64,
    minor_road: bool,
}

struct Pin {
    point: [f64; 2],
    title: String,
}

pub struct Scene {
    label: String,
    attribution: String,
    extent: [f64; 4],
    features: Vec<Feature>,
    pins: Vec<Pin>,
    estimated_heights: bool,
}

fn number(value: &Value) -> Result<f64> {
    value
        .as_f64()
        .filter(|value| value.is_finite() && value.abs() <= 1_000_000.0)
        .ok_or_else(|| "The map contains an invalid coordinate.".into())
}

fn point(value: &Value) -> Result<[f64; 2]> {
    Ok([number(&value[0])?, number(&value[1])?])
}

fn points(value: &Value, remaining: &mut usize, minimum: usize) -> Result<Vec<[f64; 2]>> {
    let points = value
        .as_array()
        .filter(|points| (minimum..=*remaining).contains(&points.len()))
        .ok_or("The map has an invalid or oversized feature.")?;
    *remaining -= points.len();
    points.iter().map(point).collect()
}

fn caption(value: &Value, max: usize) -> String {
    value
        .as_str()
        .unwrap_or_default()
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .chars()
        .filter(|c| !c.is_control())
        .take(max)
        .collect()
}

impl Scene {
    fn parse(value: &Value) -> Result<Self> {
        let bounds = &value["extent"];
        let extent = [
            number(&bounds[0])?,
            number(&bounds[1])?,
            number(&bounds[2])?,
            number(&bounds[3])?,
        ];
        if extent[2] <= extent[0] || extent[3] <= extent[1] {
            return Err("The map has no visible extent.".into());
        }
        let data = value["features"]
            .as_array()
            .filter(|features| !features.is_empty() && features.len() <= MAX_FEATURES)
            .ok_or("The map contains no drawable geometry or exceeds the size limit.")?;
        let mut remaining = MAX_POINTS;
        let mut features = Vec::with_capacity(data.len());
        let mut estimated_heights = false;
        for feature in data {
            let kind = match feature["kind"].as_str() {
                Some("building") => Kind::Building,
                Some("water") => Kind::Water,
                Some("road") => Kind::Road,
                Some("park") => Kind::Park,
                _ => continue,
            };
            let path = points(
                &feature["points"],
                &mut remaining,
                if kind == Kind::Road { 2 } else { 3 },
            )?;
            let center = path.iter().fold([0.0, 0.0], |sum, point| {
                [sum[0] + point[0], sum[1] + point[1]]
            });
            let count = path.len() as f64;
            let height = if kind == Kind::Building {
                estimated_heights |= feature["height_estimated"] == true;
                number(&feature["height"])?.clamp(0.0, 1_000.0)
            } else {
                0.0
            };
            let holes = feature["holes"]
                .as_array()
                .into_iter()
                .flatten()
                .map(|hole| points(hole, &mut remaining, 3))
                .collect::<Result<_>>()?;
            features.push(Feature {
                kind,
                points: path,
                holes,
                center: [center[0] / count, center[1] / count],
                height,
                minor_road: feature["minor_road"] == true,
            });
        }
        let mut pins = Vec::new();
        for pin in value["pins"]
            .as_array()
            .into_iter()
            .flatten()
            .take(MAX_PLACES)
        {
            let title = caption(&pin["title"], MAX_NAME);
            if !title.is_empty() {
                pins.push(Pin {
                    point: [number(&pin["x"])?, number(&pin["y"])?],
                    title,
                });
            }
        }
        let attribution = caption(&value["attribution"], 500);
        if attribution.is_empty() {
            return Err("The map did not supply its data attribution.".into());
        }
        Ok(Self {
            features,
            pins,
            extent,
            label: caption(&value["label"], 120),
            attribution,
            estimated_heights,
        })
    }
}

#[derive(Clone, Copy)]
struct Camera {
    yaw: f64,
    tilt: f64,
    zoom: f64,
    pan: [f64; 2],
}

impl Default for Camera {
    fn default() -> Self {
        Self {
            yaw: -0.61,
            tilt: 0.56,
            zoom: 1.0,
            pan: [0.0, 0.0],
        }
    }
}

struct Projector {
    scale: f64,
    center: [f64; 2],
    screen: NSPoint,
    sin: f64,
    cos: f64,
    tilt_sin: f64,
    tilt_cos: f64,
}

impl Projector {
    fn new(frame: NSRect, extent: [f64; 4], camera: Camera) -> Self {
        let [left, bottom, right, top] = extent;
        let diameter = (right - left).hypot(top - bottom).max(1.0);
        let (sin, cos) = camera.yaw.sin_cos();
        let (tilt_sin, tilt_cos) = camera.tilt.sin_cos();
        let view_width = frame.size.width * 0.86;
        let view_height = frame.size.height * 0.8 / tilt_cos.max(0.65);
        let scale = view_width.min(view_height) / diameter * camera.zoom;
        Self {
            scale,
            center: [(left + right) * 0.5, (bottom + top) * 0.5],
            screen: NSPoint::new(
                frame.mid().x + camera.pan[0],
                frame.mid().y + 6.0 + camera.pan[1],
            ),
            sin,
            cos,
            tilt_sin,
            tilt_cos,
        }
    }

    fn depth(&self, point: [f64; 2]) -> f64 {
        (point[0] - self.center[0]) * self.sin + (point[1] - self.center[1]) * self.cos
    }

    fn project(&self, point: [f64; 2], height: f64) -> NSPoint {
        let x = point[0] - self.center[0];
        let y = point[1] - self.center[1];
        NSPoint::new(
            self.screen.x + self.scale * (x * self.cos - y * self.sin),
            self.screen.y
                - self.scale * (self.depth(point) * self.tilt_cos + height * self.tilt_sin),
        )
    }

    fn ring(&self, path: &NSBezierPath, points: &[[f64; 2]], height: f64, closed: bool) {
        path.moveToPoint(self.project(points[0], height));
        for &point in &points[1..] {
            path.lineToPoint(self.project(point, height));
        }
        if closed {
            path.closePath();
        }
    }

    fn surface(&self, feature: &Feature, height: f64) -> Retained<NSBezierPath> {
        let path = NSBezierPath::bezierPath();
        path.setWindingRule(NSWindingRule::EvenOdd);
        self.ring(&path, &feature.points, height, feature.kind != Kind::Road);
        for hole in &feature.holes {
            self.ring(&path, hole, height, true);
        }
        path
    }
}

struct PinView {
    box_view: Retained<NSBox>,
    label: Retained<NSTextField>,
    point: [f64; 2],
    width: f64,
}

struct MapState {
    scene: Arc<Scene>,
    excerpt: bool,
    camera: Cell<Camera>,
    controls: RefCell<Vec<Retained<NSButton>>>,
    labels: RefCell<Option<(Retained<NSTextField>, Retained<NSTextField>)>>,
    pins: RefCell<Vec<PinView>>,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = MapState]
    struct MapCanvas;

    impl MapCanvas {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(acceptsFirstResponder))]
        fn accepts_first_responder(&self) -> bool { !self.ivars().excerpt }

        #[unsafe(method_id(hitTest:))]
        fn hit_test(&self, point: NSPoint) -> Option<Retained<NSView>> {
            if self.ivars().excerpt {
                None
            } else {
                unsafe { msg_send![super(self), hitTest: point] }
            }
        }

        #[unsafe(method(setFrameSize:))]
        fn resize(&self, size: NSSize) {
            unsafe { msg_send![super(self), setFrameSize: size] }
            self.place_controls();
        }

        #[unsafe(method(drawRect:))]
        fn draw_view(&self, _: NSRect) {
            self.draw_map();
        }

        #[unsafe(method(mouseDown:))]
        fn select_map(&self, _: &NSEvent) {
            if let Some(window) = self.window() {
                window.makeFirstResponder(Some(self));
            }
        }

        #[unsafe(method(mouseDragged:))]
        fn drag_map(&self, event: &NSEvent) {
            let size = self.viewport().size;
            let pan = event.modifierFlags().contains(NSEventModifierFlags::Shift);
            self.with_camera(|camera| {
                if pan {
                    camera.pan[0] = (camera.pan[0] + event.deltaX()).clamp(-size.width, size.width);
                    camera.pan[1] = (camera.pan[1] + event.deltaY()).clamp(-size.height, size.height);
                } else {
                    camera.yaw += event.deltaX() * 0.009;
                    camera.tilt = (camera.tilt + event.deltaY() * 0.008).clamp(0.0, 1.15);
                }
            });
        }

        #[unsafe(method(scrollWheel:))]
        fn scroll_map(&self, event: &NSEvent) {
            self.zoom((event.scrollingDeltaY() * 0.015).clamp(-0.25, 0.25).exp());
        }

        #[unsafe(method(magnifyWithEvent:))]
        fn pinch_map(&self, event: &NSEvent) {
            self.zoom((1.0 + event.magnification()).clamp(0.75, 1.25));
        }

        #[unsafe(method(mapControl:))]
        fn control_action(&self, control: &NSButton) {
            match control.tag() {
                0 => self.with_camera(|camera| camera.yaw -= 0.25),
                1 => self.with_camera(|camera| camera.yaw += 0.25),
                2 => self.zoom(0.8),
                3 => self.zoom(1.25),
                4 => self.with_camera(|camera| *camera = Camera::default()),
                _ => {}
            }
        }

        #[unsafe(method(keyDown:))]
        fn map_key(&self, event: &NSEvent) {
            match event.keyCode() {
                123 => self.with_camera(|camera| camera.yaw -= 0.25),
                124 => self.with_camera(|camera| camera.yaw += 0.25),
                125 => self.with_camera(|camera| camera.tilt = (camera.tilt + 0.1).min(1.15)),
                126 => self.with_camera(|camera| camera.tilt = (camera.tilt - 0.1).max(0.0)),
                _ => match event.charactersIgnoringModifiers().as_deref().map(ToString::to_string).as_deref() {
                    Some("+" | "=") => self.zoom(1.25),
                    Some("-" | "_") => self.zoom(0.8),
                    Some("0") => self.with_camera(|camera| *camera = Camera::default()),
                    _ => unsafe { msg_send![super(self), keyDown: event] },
                },
            }
        }
    }
);

impl MapCanvas {
    fn new(scene: Arc<Scene>, excerpt: Option<NSRect>, mtm: MainThreadMarker) -> Retained<Self> {
        let state = MapState {
            scene,
            excerpt: excerpt.is_some(),
            camera: Cell::new(Camera {
                zoom: if excerpt.is_some() { 1.1 } else { 1.0 },
                ..Camera::default()
            }),
            controls: RefCell::new(Vec::new()),
            labels: RefCell::new(None),
            pins: RefCell::new(Vec::new()),
        };
        let frame = excerpt.unwrap_or_else(|| rect(0.0, 0.0, WINDOW_WIDTH, WINDOW_HEIGHT));
        let view: Retained<Self> =
            unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: frame] };
        if excerpt.is_none() {
            view.add_controls(mtm);
        }
        view.add_pins(mtm);
        view.place_controls();
        view
    }

    fn add_controls(&self, mtm: MainThreadMarker) {
        let hint = label("Drag to rotate · Scroll to zoom", 12.0, false, mtm);
        hint.setTextColor(Some(&NSColor::secondaryLabelColor()));
        hint.setToolTip(Some(&string(
            "Drag to rotate. Shift-drag to pan. Scroll or pinch to zoom.",
        )));
        let scene = &self.ivars().scene;
        let attribution = if scene.estimated_heights {
            format!(
                "{} · Some building heights are estimated",
                scene.attribution
            )
        } else {
            scene.attribution.clone()
        };
        let attribution_label = label(&attribution, 11.0, false, mtm);
        attribution_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        attribution_label.setToolTip(Some(&string(&attribution)));
        self.addSubview(&hint);
        self.addSubview(&attribution_label);
        self.ivars().labels.replace(Some((hint, attribution_label)));

        for (index, (title, icon)) in [
            ("Rotate left", "rotate.left"),
            ("Rotate right", "rotate.right"),
            ("Zoom out", "minus.magnifyingglass"),
            ("Zoom in", "plus.magnifyingglass"),
            ("Reset view", "arrow.counterclockwise"),
        ]
        .into_iter()
        .enumerate()
        {
            let control = NSButton::new(mtm);
            control.setTitle(&string(""));
            control.setBezelStyle(NSBezelStyle::Push);
            control.setTag(index as isize);
            symbol(&control, icon);
            if control.image().is_none() {
                control.setTitle(&string(title));
            }
            description(&control, title);
            control.setToolTip(Some(&string(title)));
            unsafe {
                control.setTarget(Some(self));
                control.setAction(Some(sel!(mapControl:)));
            }
            self.addSubview(&control);
            self.ivars().controls.borrow_mut().push(control);
        }
    }

    fn add_pins(&self, mtm: MainThreadMarker) {
        for pin in &self.ivars().scene.pins {
            let box_view = NSBox::new(mtm);
            box_view.setBoxType(NSBoxType::Custom);
            box_view.setBorderWidth(0.0);
            box_view.setCornerRadius(7.0);
            box_view.setContentViewMargins(NSSize::ZERO);
            box_view.setFillColor(&NSColor::controlBackgroundColor());
            let title = label(
                &pin.title,
                if self.ivars().excerpt { 10.0 } else { 12.0 },
                true,
                mtm,
            );
            let width = (title.fittingSize().width + 16.0).clamp(58.0, 260.0);
            title.setToolTip(Some(&string(&pin.title)));
            let tag = crate::views::Canvas::new(rect(0.0, 0.0, width, 23.0), mtm);
            tag.addSubview(&title);
            box_view.setContentView(Some(&tag));
            self.addSubview(&box_view);
            self.ivars().pins.borrow_mut().push(PinView {
                box_view,
                label: title,
                point: pin.point,
                width,
            });
        }
    }

    fn viewport(&self) -> NSRect {
        if self.ivars().excerpt {
            return self.bounds();
        }
        let size = self.bounds().size;
        rect(
            HORIZONTAL_MARGIN,
            TOP,
            (size.width - 2.0 * HORIZONTAL_MARGIN).max(1.0),
            (size.height - TOP - FOOTER).max(1.0),
        )
    }

    fn projector(&self) -> Projector {
        Projector::new(
            self.viewport(),
            self.ivars().scene.extent,
            self.ivars().camera.get(),
        )
    }

    fn place_controls(&self) {
        let size = self.bounds().size;
        let mut right = size.width - HORIZONTAL_MARGIN;
        for button in self.ivars().controls.borrow().iter().rev() {
            let width = button_width(button);
            right -= width;
            button.setFrame(rect(right, 11.0, width, 28.0));
            right -= 5.0;
        }
        if let Some((hint, attribution)) = self.ivars().labels.borrow().as_ref() {
            hint.setFrame(rect(HORIZONTAL_MARGIN, 15.0, (right - 20.0).max(0.0), 20.0));
            attribution.setFrame(rect(
                HORIZONTAL_MARGIN,
                size.height - 27.0,
                (size.width - 2.0 * HORIZONTAL_MARGIN).max(0.0),
                20.0,
            ));
        }
        self.place_pins();
        self.setNeedsDisplay(true);
    }

    fn place_pins(&self) {
        let viewport = self.viewport();
        let camera = self.projector();
        let mut occupied: Vec<NSRect> = Vec::new();
        for pin in self.ivars().pins.borrow().iter() {
            let start = camera.project(pin.point, 0.0);
            if start.x < viewport.min().x
                || start.x > viewport.max().x
                || start.y < viewport.min().y
                || start.y > viewport.max().y
                || viewport.size.width < pin.width + 10.0
                || viewport.size.height < 30.0
            {
                pin.box_view.setHidden(true);
                continue;
            }
            pin.box_view.setHidden(false);
            let x =
                (start.x + 10.0).clamp(viewport.min().x + 5.0, viewport.max().x - pin.width - 5.0);
            let candidate = |offset: f64| {
                rect(
                    x,
                    (start.y + offset).clamp(viewport.min().y + 4.0, viewport.max().y - 28.0),
                    pin.width,
                    23.0,
                )
            };
            let frame = [-32.0, 9.0, -57.0, 34.0]
                .into_iter()
                .map(candidate)
                .find(|frame| {
                    occupied.iter().all(|other| {
                        frame.max().x <= other.min().x
                            || other.max().x <= frame.min().x
                            || frame.max().y <= other.min().y - 2.0
                            || other.max().y <= frame.min().y - 2.0
                    })
                });
            pin.box_view.setHidden(frame.is_none());
            if let Some(frame) = frame {
                pin.box_view.setFrame(frame);
                pin.label.setFrame(rect(7.0, 3.0, pin.width - 14.0, 17.0));
                occupied.push(frame);
            }
        }
    }

    fn with_camera(&self, change: impl FnOnce(&mut Camera)) {
        let mut state = self.ivars().camera.get();
        change(&mut state);
        self.ivars().camera.set(state);
        self.place_pins();
        self.setNeedsDisplay(true);
    }

    fn zoom(&self, amount: f64) {
        self.with_camera(|camera| camera.zoom = (camera.zoom * amount).clamp(0.7, 4.0));
    }

    fn draw_map(&self) {
        let frame = self.viewport();
        let camera = self.projector();
        let bounds = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(frame, 12.0, 12.0);
        if !self.ivars().excerpt {
            NSColor::windowBackgroundColor().setFill();
            NSBezierPath::bezierPathWithRect(self.bounds()).fill();
        }
        NSGraphicsContext::saveGraphicsState_class();
        bounds.addClip();
        NSColor::controlBackgroundColor().setFill();
        bounds.fill();

        let scene = &self.ivars().scene;
        for kind in [Kind::Park, Kind::Water, Kind::Road] {
            let tint = match kind {
                Kind::Park => NSColor::systemGreenColor().colorWithAlphaComponent(0.20),
                Kind::Water => NSColor::systemBlueColor().colorWithAlphaComponent(0.31),
                _ => NSColor::labelColor().colorWithAlphaComponent(0.24),
            };
            for feature in scene.features.iter().filter(|feature| feature.kind == kind) {
                let path = camera.surface(feature, 0.0);
                if kind == Kind::Road {
                    tint.setStroke();
                    let meters = if feature.minor_road { 1.8 } else { 4.0 };
                    path.setLineWidth((camera.scale * meters).clamp(0.65, 3.6));
                    path.stroke();
                } else {
                    tint.setFill();
                    path.fill();
                }
            }
        }
        let mut buildings = scene
            .features
            .iter()
            .filter(|feature| feature.kind == Kind::Building)
            .collect::<Vec<_>>();
        buildings.sort_by(|left, right| {
            camera
                .depth(right.center)
                .total_cmp(&camera.depth(left.center))
        });
        let roof = NSColor::secondaryLabelColor().colorWithAlphaComponent(0.31);
        let edge = NSColor::secondaryLabelColor().colorWithAlphaComponent(0.33);
        let lit_wall = NSColor::secondaryLabelColor().colorWithAlphaComponent(0.38);
        let dark_wall = NSColor::secondaryLabelColor().colorWithAlphaComponent(0.57);
        for building in buildings {
            if building.height > 0.0 {
                for (index, ring) in std::iter::once(&building.points)
                    .chain(&building.holes)
                    .enumerate()
                {
                    let edges = || ring.iter().zip(ring.iter().cycle().skip(1));
                    let area_twice = edges().map(|(a, b)| a[0] * b[1] - b[0] * a[1]).sum::<f64>();
                    let facing = area_twice.signum() * if index == 0 { 1.0 } else { -1.0 };
                    for (&a, &b) in ring.iter().zip(ring.iter().cycle().skip(1)) {
                        let a_floor = camera.project(a, 0.0);
                        let b_floor = camera.project(b, 0.0);
                        if (b_floor.x - a_floor.x) * facing <= 0.0 {
                            continue;
                        }
                        let wall = NSBezierPath::bezierPath();
                        wall.moveToPoint(a_floor);
                        wall.lineToPoint(b_floor);
                        wall.lineToPoint(camera.project(b, building.height));
                        wall.lineToPoint(camera.project(a, building.height));
                        wall.closePath();
                        if (b_floor.x - a_floor.x).abs() > (b_floor.y - a_floor.y).abs() {
                            lit_wall.setFill();
                        } else {
                            dark_wall.setFill();
                        }
                        wall.fill();
                    }
                }
            }
            let path = camera.surface(building, building.height);
            roof.setFill();
            path.fill();
            edge.setStroke();
            path.setLineWidth(0.65);
            path.stroke();
        }
        for pin in self.ivars().pins.borrow().iter() {
            let origin = camera.project(pin.point, 0.0);
            if !pin.box_view.isHidden() {
                let tag = pin.box_view.frame();
                let leader = NSBezierPath::bezierPath();
                leader.moveToPoint(origin);
                leader.lineToPoint(NSPoint::new(tag.min().x + 4.0, tag.mid().y));
                leader.setLineWidth(1.0);
                NSColor::secondaryLabelColor()
                    .colorWithAlphaComponent(0.52)
                    .setStroke();
                leader.stroke();
            }
            NSColor::controlBackgroundColor().setFill();
            NSBezierPath::bezierPathWithOvalInRect(rect(
                origin.x - 6.0,
                origin.y - 6.0,
                12.0,
                12.0,
            ))
            .fill();
            NSColor::systemOrangeColor().setFill();
            NSBezierPath::bezierPathWithOvalInRect(rect(origin.x - 4.0, origin.y - 4.0, 8.0, 8.0))
                .fill();
        }
        NSGraphicsContext::restoreGraphicsState_class();
        NSColor::separatorColor().setStroke();
        bounds.setLineWidth(0.75);
        bounds.stroke();
    }
}

pub fn window(scene: Arc<Scene>, mtm: MainThreadMarker) -> Retained<NSWindow> {
    let title = if scene.label.is_empty() {
        "3D map".to_owned()
    } else {
        scene.label.clone()
    };
    let canvas = MapCanvas::new(scene, None, mtm);
    let window = unsafe {
        let window = NSWindow::initWithContentRect_styleMask_backing_defer(
            NSWindow::alloc(mtm),
            rect(0.0, 0.0, WINDOW_WIDTH, WINDOW_HEIGHT),
            NSWindowStyleMask::Titled | NSWindowStyleMask::Closable | NSWindowStyleMask::Resizable,
            NSBackingStoreType::Buffered,
            false,
        );
        window.setReleasedWhenClosed(false);
        window
    };
    window.setMinSize(NSSize::new(520.0, 380.0));
    window.setTitle(&string(&title));
    window.setContentView(Some(&canvas));
    window.makeFirstResponder(Some(&canvas));
    window.center();
    window
}

define_class!(
    #[unsafe(super(NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = Retained<NSWindow>]
    struct Standalone;

    unsafe impl NSObjectProtocol for Standalone {}
    unsafe impl NSApplicationDelegate for Standalone {
        #[unsafe(method(applicationDidFinishLaunching:))]
        fn launched(&self, _: &NSNotification) {
            let app = NSApplication::sharedApplication(self.mtm());
            #[allow(deprecated)]
            app.activateIgnoringOtherApps(true);
            self.ivars().makeKeyAndOrderFront(None);
        }

        #[unsafe(method(applicationShouldTerminateAfterLastWindowClosed:))]
        fn close_with_window(&self, _: &NSApplication) -> bool { true }
    }
);

pub fn standalone(socket: &Path, names: &[String], mtm: MainThreadMarker) -> Result<()> {
    let response = request(socket, places(names.iter().map(|name| name.trim()))?)?;
    let app = NSApplication::sharedApplication(mtm);
    app.setActivationPolicy(NSApplicationActivationPolicy::Accessory);
    let window = window(response, mtm);
    let target: Retained<Standalone> =
        unsafe { msg_send![super(Standalone::alloc(mtm).set_ivars(window)), init] };
    app.setDelegate(Some(ProtocolObject::from_ref(&*target)));
    app.run();
    Ok(())
}

#[cfg(debug_assertions)]
pub fn fixture() -> Result<Arc<Scene>> {
    let fixture = json!({
        "label": "Historic waterfront",
        "attribution": "© OpenStreetMap contributors (ODbL)",
        "extent": [-160, -140, 160, 140],
        "features": [
            {"kind":"water", "points":[[-160,55],[160,55],[160,140],[-160,140]]},
            {"kind":"park", "points":[[-140,-10],[-85,-10],[-85,52],[-140,52]]},
            {"kind":"road", "points":[[-160,48],[160,48]]},
            {"kind":"road", "points":[[-160,-63],[160,-63]]},
            {"kind":"road", "minor_road":true, "points":[[-72,-140],[-72,55]]},
            {"kind":"road", "points":[[64,-140],[64,55]]},
            {"kind":"building", "height":35, "points":[[-45,-52],[33,-52],[33,-12],[-45,-12]],
             "holes":[[[-10,-41],[12,-41],[12,-24],[-10,-24]]]},
            {"kind":"building", "height":18, "height_estimated":true, "points":[[-45,3],[35,3],[35,29],[-45,29]]},
            {"kind":"building", "height":24, "points":[[77,-55],[145,-55],[145,18],[77,18]]},
            {"kind":"building", "height":27, "points":[[-152,-126],[-90,-126],[-90,-79],[-152,-79]]},
            {"kind":"building", "height":23, "points":[[76,-126],[146,-126],[146,-79],[76,-79]]}
        ],
        "pins": [{"x":-14,"y":-72,"title":"Town hall square"}, {"x":62,"y":44,"title":"Waterfront promenade"}]
    });
    Scene::parse(&fixture).map(Arc::new)
}

#[cfg(debug_assertions)]
pub fn check_layout(mtm: MainThreadMarker) -> Result<Retained<NSView>> {
    let window = window(fixture()?, mtm);
    let content = window.contentView().ok_or("The map has no view.")?;
    let view = content
        .clone()
        .downcast::<MapCanvas>()
        .map_err(|_| "Map has no native canvas.")?;
    let original = view
        .projector()
        .project(view.ivars().pins.borrow()[0].point, 0.0);
    view.window()
        .ok_or("Map has no native window.")?
        .setContentSize(NSSize::new(520.0, 380.0));
    let after_resize = view
        .projector()
        .project(view.ivars().pins.borrow()[0].point, 0.0);
    if after_resize == original {
        return Err("The map did not adapt to the smaller window.".into());
    }
    for (index, control) in view.ivars().controls.borrow().iter().enumerate() {
        crate::layout_check::fit_button(control)?;
        if control.frame().max().x > view.bounds().size.width {
            return Err("A map control is clipped in the smallest window.".into());
        }
        if index == 1 {
            // The target MapCanvas is retained by this check throughout dispatch.
            unsafe { control.performClick(None) };
        }
    }
    let rotated = view
        .projector()
        .project(view.ivars().pins.borrow()[0].point, 0.0);
    if rotated == after_resize
        || view
            .ivars()
            .pins
            .borrow()
            .iter()
            .any(|pin| pin.box_view.isHidden())
    {
        return Err("Native map rotation did not retain both visible location markers.".into());
    }
    window.setContentView(None);
    Ok(content)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn map_command_requires_a_token_and_bounds_place_count() {
        let names =
            command_places(command("/MAP Hamburg Rathaus; Jungfernstieg").unwrap()).unwrap();
        assert_eq!(names, ["Hamburg Rathaus", "Jungfernstieg"]);
        assert!(command("/mapping format").is_none());
        assert!(command_places("").is_err());
        assert!(command_places("A;B;C;D").is_err());
        assert!(command_places("A\nprivate").is_err());
    }

    #[test]
    fn map_rejects_bad_geometry_and_uncredited_data() {
        let data =
            json!({"extent":[0,0,10,10], "features":[{"kind":"road","points":[[1,2],[5,7]]}]});
        assert!(Scene::parse(&data).is_err());
        let mut credited = data;
        credited["attribution"] = json!("Fixture");
        assert!(Scene::parse(&credited).is_ok());
        credited["features"][0]["points"][0] = json!([1e15, 2]);
        assert!(Scene::parse(&credited).is_err());
    }
}
