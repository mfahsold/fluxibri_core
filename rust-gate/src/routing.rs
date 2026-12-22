//! Pure routing logic — port of powergate/routing.py
//!
//! Model-agnostic: routes based on capability, not model name.

use serde::{Deserialize, Serialize};

/// Check if a path is an image endpoint.
pub fn is_image_path(path: &str) -> bool {
    path.starts_with("/v1/images/")
}

/// Route result.
#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct Route {
    pub capability: String,
    pub requested: String,
    /// Selected channel name, distinct from the upstream model ID.
    pub channel: Option<String>,
    pub served_model: String,
    pub status: u16,
    pub error_type: String,
    pub error_message: String,
    pub retry_after_s: u32,
    pub refused: bool,
}

impl Default for Route {
    fn default() -> Self {
        Route {
            capability: String::new(),
            requested: String::new(),
            channel: None,
            served_model: String::new(),
            status: 200,
            error_type: String::new(),
            error_message: String::new(),
            retry_after_s: 0,
            refused: false,
        }
    }
}

/// Select an image route without substituting a different requested model.
/// A matching prefix is preferred, then the named model is searched across
/// image channels, matching the Python gate's capability-alias behaviour.
pub fn select_image_route(
    channels: &[(String, String, Vec<String>)], // (name, capability, models)
    requested: &str,
) -> Route {
    let is_image = |entry: &&(String, String, Vec<String>)| entry.1 == "image";
    let (selected, model) = if requested.is_empty() {
        let channel = channels.iter().find(is_image);
        (
            channel,
            channel
                .and_then(|entry| entry.2.first())
                .map(String::as_str),
        )
    } else {
        let (prefix, wanted) = match requested.split_once(':') {
            Some((name, bare)) => (Some(name), bare),
            None => (None, requested),
        };
        let exact_channel = prefix.and_then(|name| {
            channels
                .iter()
                .filter(is_image)
                .find(|entry| entry.0 == name && entry.2.iter().any(|model| model == wanted))
        });
        let channel = exact_channel.or_else(|| {
            channels
                .iter()
                .filter(is_image)
                .find(|entry| entry.2.iter().any(|model| model == wanted))
        });
        (channel, Some(wanted))
    };

    if selected.is_none() && requested.is_empty() {
        return Route {
            capability: "image".to_string(),
            requested: requested.to_string(),
            status: 503,
            error_type: "image_unavailable".to_string(),
            error_message: "no local image worker is configured".to_string(),
            ..Default::default()
        };
    }

    let (channel, model) = match (selected, model) {
        (Some(channel), Some(model)) => (channel, model),
        _ => {
            return Route {
                capability: "image".to_string(),
                requested: requested.to_string(),
                status: 400,
                error_type: "bad_request".to_string(),
                error_message: "the requested image model is unavailable".to_string(),
                ..Default::default()
            }
        }
    };

    Route {
        capability: "image".to_string(),
        requested: requested.to_string(),
        channel: Some(channel.0.clone()),
        served_model: model.to_string(),
        status: 200,
        ..Default::default()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_is_image_path() {
        assert!(is_image_path("/v1/images/generations"));
        assert!(is_image_path("/v1/images/edits"));
        assert!(!is_image_path("/v1/chat/completions"));
        assert!(!is_image_path("/healthz"));
    }

    #[test]
    fn test_select_image_route_explicit() {
        let channels = vec![(
            "pixelart".to_string(),
            "image".to_string(),
            vec!["pixelart".to_string(), "pixelart-sdxl".to_string()],
        )];
        let route = select_image_route(&channels, "pixelart:pixelart");
        assert_eq!(route.status, 200);
        assert_eq!(route.channel.as_deref(), Some("pixelart"));
        assert_eq!(route.served_model, "pixelart");
    }

    #[test]
    fn test_select_image_route_search() {
        let channels = vec![
            (
                "image".to_string(),
                "image".to_string(),
                vec!["flux2-klein-4b".to_string()],
            ),
            (
                "pixelart".to_string(),
                "image".to_string(),
                vec!["pixelart".to_string()],
            ),
        ];
        let route = select_image_route(&channels, "image:pixelart");
        assert_eq!(route.status, 200);
        assert_eq!(route.channel.as_deref(), Some("pixelart"));
        assert_eq!(route.served_model, "pixelart");
    }

    #[test]
    fn test_select_image_route_no_channel() {
        let channels: Vec<(String, String, Vec<String>)> = vec![];
        let route = select_image_route(&channels, "");
        assert_eq!(route.status, 503);
        assert_eq!(route.error_type, "image_unavailable");
        assert_eq!(route.channel, None);
    }

    #[test]
    fn refuses_unknown_models_and_preserves_channel_aliases() {
        let channels = vec![
            ("image".into(), "image".into(), vec!["flux".into()]),
            ("pixelart".into(), "image".into(), vec!["pixelart".into()]),
            ("text".into(), "text".into(), vec!["pixelart".into()]),
        ];
        for requested in ["missing", "image:missing", "pixelart:missing", "image:"] {
            let route = select_image_route(&channels, requested);
            assert_eq!(
                (
                    route.status,
                    route.error_type.as_str(),
                    route.channel.as_deref(),
                    route.served_model.as_str()
                ),
                (400, "bad_request", None, ""),
                "{requested}"
            );
        }
        // These goldens mirror select_image_route in powergate/routing.py
        // with metering disabled and the same ordered channel inventory.
        for (requested, expected_channel, expected_model) in [
            ("", "image", "flux"),
            ("pixelart", "pixelart", "pixelart"),
            ("image:pixelart", "pixelart", "pixelart"),
            ("pixelart:pixelart", "pixelart", "pixelart"),
            ("missing:pixelart", "pixelart", "pixelart"),
            ("pixelart:flux", "image", "flux"),
            ("text:pixelart", "pixelart", "pixelart"),
        ] {
            let route = select_image_route(&channels, requested);
            assert_eq!(
                (
                    route.status,
                    route.channel.as_deref(),
                    route.served_model.as_str()
                ),
                (200, Some(expected_channel), expected_model),
                "{requested}"
            );
        }
        let no_models = vec![("image".into(), "image".into(), vec![])];
        assert_eq!(select_image_route(&no_models, "").status, 400);
        assert_eq!(select_image_route(&[], "image:missing").status, 400);
        // Python chooses the first image channel even if a later one has a model.
        let empty_first = vec![
            ("empty".into(), "image".into(), vec![]),
            ("later".into(), "image".into(), vec!["available".into()]),
        ];
        let empty_route = select_image_route(&empty_first, "");
        assert_eq!(
            (
                empty_route.status,
                empty_route.channel,
                empty_route.served_model.as_str()
            ),
            (400, None, "")
        );
        let shared_model = vec![
            ("other".into(), "image".into(), vec!["shared".into()]),
            ("image".into(), "image".into(), vec!["shared".into()]),
        ];
        let explicit = select_image_route(&shared_model, "image:shared");
        assert_eq!(
            (explicit.channel.as_deref(), explicit.served_model.as_str()),
            (Some("image"), "shared")
        );
        let first = select_image_route(&shared_model, "shared");
        assert_eq!(
            (first.channel.as_deref(), first.served_model.as_str()),
            (Some("other"), "shared")
        );
        let reversed: Vec<_> = shared_model.into_iter().rev().collect();
        let first = select_image_route(&reversed, "shared");
        assert_eq!(
            (first.channel.as_deref(), first.served_model.as_str()),
            (Some("image"), "shared")
        );
    }
}
