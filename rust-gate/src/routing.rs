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
            served_model: String::new(),
            status: 200,
            error_type: String::new(),
            error_message: String::new(),
            retry_after_s: 0,
            refused: false,
        }
    }
}

/// Select an image route based on requested model and available channels.
/// Model-agnostic: searches channels by capability, not by model name.
pub fn select_image_route(
    channels: &[(String, String, Vec<String>)],  // (name, capability, models)
    requested: &str,
) -> Route {
    // requested = "image:pixelart" or "pixelart" or "channel:model"
    let mut channel_name = String::new();
    let mut model = String::new();

    // Parse "channel:model" form
    if requested.contains(':') {
        let parts: Vec<&str> = requested.splitn(2, ':').collect();
        if parts.len() == 2 {
            let name = parts[0];
            let bare = parts[1];
            // Check if name is a channel
            for (ch_name, cap, models) in channels {
                if ch_name == name && cap == "image" && models.contains(&bare.to_string()) {
                    channel_name = name.to_string();
                    model = bare.to_string();
                    break;
                }
            }
        }
    }

    // If no explicit channel, search all channels
    if channel_name.is_empty() {
        let wanted = if requested.contains(':') {
            requested.splitn(2, ':').nth(1).unwrap_or(requested)
        } else {
            requested
        };
        for (ch_name, cap, models) in channels {
            if cap == "image" && models.contains(&wanted.to_string()) {
                channel_name = ch_name.clone();
                model = wanted.to_string();
                break;
            }
        }
    }

    // If still no channel, use first image channel
    if channel_name.is_empty() {
        for (ch_name, cap, models) in channels {
            if cap == "image" && !models.is_empty() {
                channel_name = ch_name.clone();
                model = models[0].clone();
                break;
            }
        }
    }

    if channel_name.is_empty() {
        return Route {
            capability: "image".to_string(),
            requested: requested.to_string(),
            status: 503,
            error_type: "image_unavailable".to_string(),
            error_message: "no image channel available".to_string(),
            ..Default::default()
        };
    }

    Route {
        capability: "image".to_string(),
        requested: requested.to_string(),
        served_model: format!("{}:{}", channel_name, model),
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
        let channels = vec![
            ("pixelart".to_string(), "image".to_string(), vec!["pixelart".to_string(), "pixelart-sdxl".to_string()]),
        ];
        let route = select_image_route(&channels, "pixelart:pixelart");
        assert_eq!(route.status, 200);
        assert_eq!(route.served_model, "pixelart:pixelart");
    }

    #[test]
    fn test_select_image_route_search() {
        let channels = vec![
            ("image".to_string(), "image".to_string(), vec!["flux2-klein-4b".to_string()]),
            ("pixelart".to_string(), "image".to_string(), vec!["pixelart".to_string()]),
        ];
        let route = select_image_route(&channels, "image:pixelart");
        assert_eq!(route.status, 200);
        assert_eq!(route.served_model, "pixelart:pixelart");
    }

    #[test]
    fn test_select_image_route_no_channel() {
        let channels: Vec<(String, String, Vec<String>)> = vec![];
        let route = select_image_route(&channels, "image:pixelart");
        assert_eq!(route.status, 503);
        assert_eq!(route.error_type, "image_unavailable");
    }
}
