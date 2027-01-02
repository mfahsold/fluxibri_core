//! Private attachment staging and safe bounded ImageIO thumbnail decoding.

use objc2::rc::Retained;
use objc2_app_kit::*;
use objc2_foundation::NSURL;
use std::fs;
use std::io::{self, Read};
use std::os::unix::ffi::OsStrExt;
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};

use super::string;

const MAX_FILE: u64 = 64 * 1024 * 1024;
const IMAGES: &[&str] = &["png", "jpg", "jpeg", "tif", "tiff", "webp", "bmp"];
const DOCUMENTS: &[&str] = &[
    "pdf", "txt", "text", "md", "markdown", "rst", "org", "csv", "tsv", "json", "jsonl", "yaml",
    "yml", "toml", "ini", "cfg", "log", "html", "htm", "xml", "eml", "srt", "vtt", "docx", "xlsx",
    "pptx",
];

pub struct Attachment {
    pub path: PathBuf,
    pub name: String,
    pub preview: Option<Retained<NSImage>>,
    scratch: PathBuf,
}

impl Attachment {
    pub fn open(path: PathBuf, roots: &[PathBuf]) -> crate::session::Result<Self> {
        let name = path
            .file_name()
            .and_then(|name| name.to_str())
            .ok_or("Choose a supported image or document.")?;
        let source = fs::canonicalize(&path).map_err(|error| error.to_string())?;
        if !roots.iter().any(|root| source.starts_with(root)) {
            return Err("Choose a file from an approved folder. Open More → Diagnostics to see the folders.".into());
        }
        let metadata = source.metadata().map_err(|error| error.to_string())?;
        if !metadata.is_file() || metadata.len() == 0 {
            return Err("Choose a readable file.".into());
        }
        if metadata.len() > MAX_FILE {
            return Err("Choose a file up to 64 MB.".into());
        }
        let file = fs::File::open(&source).map_err(|error| error.to_string())?;
        Self::stage(name, file)
    }

    pub fn pasted_image(board: &NSPasteboard) -> Option<crate::session::Result<Self>> {
        for (kind, name) in [
            (unsafe { NSPasteboardTypePNG }, "Pasted image.png"),
            (unsafe { NSPasteboardTypeTIFF }, "Pasted image.tiff"),
        ] {
            if let Some(data) = board.dataForType(kind) {
                // AppKit supplies an immutable, retained NSData for the paste.
                return Some(Self::stage(name, unsafe { data.as_bytes_unchecked() }));
            }
        }
        None
    }

    fn stage(name: &str, source: impl Read) -> crate::session::Result<Self> {
        let suffix = Path::new(name)
            .extension()
            .and_then(|part| part.to_str())
            .unwrap_or_default()
            .to_ascii_lowercase();
        let image = IMAGES.contains(&suffix.as_str());
        if (!image && !DOCUMENTS.contains(&suffix.as_str())) || name.contains(['\n', '\r', '»']) {
            return Err("Choose a supported image or document.".into());
        }

        // Copy with the AppKit client's access to the selected file. The
        // LaunchAgent can read the private copy without access to Downloads.
        let mut template = *b"/tmp/fluxibri-attachment-XXXXXX\0";
        let folder = unsafe { libc::mkdtemp(template.as_mut_ptr().cast()) };
        if folder.is_null() {
            return Err(std::io::Error::last_os_error().to_string());
        }
        let bytes = unsafe { std::ffi::CStr::from_ptr(folder) }.to_bytes();
        let scratch = PathBuf::from(std::ffi::OsStr::from_bytes(bytes));
        let path = scratch.join(name);
        let mut attachment = Self {
            name: name.into(),
            path,
            scratch,
            preview: None,
        };
        let mut staged = fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .mode(0o600)
            .open(&attachment.path)
            .map_err(|error| error.to_string())?;
        let bytes = io::copy(&mut source.take(MAX_FILE + 1), &mut staged)
            .map_err(|error| error.to_string())?;
        if bytes == 0 {
            return Err("Choose a readable file.".into());
        }
        if bytes > MAX_FILE {
            return Err("Choose a file up to 64 MB.".into());
        }
        if image {
            attachment.preview =
                Some(thumbnail(&attachment.path).ok_or("Fluxibri could not preview this image.")?);
        }
        Ok(attachment)
    }
}

impl Drop for Attachment {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.scratch);
    }
}

// Decode a small preview and keep the staged file for the document reader.
pub fn thumbnail(path: &Path) -> Option<Retained<NSImage>> {
    let url = NSURL::fileURLWithPath(&string(path.to_str()?));
    image_io::from_url(&url)
}

pub fn thumbnail_data(data: &objc2_foundation::NSData) -> Option<Retained<NSImage>> {
    image_io::from_data(data)
}

mod image_io {
    use objc2::rc::Retained;
    use objc2::{AnyThread, msg_send};
    use objc2_app_kit::NSImage;
    use objc2_foundation::{NSData, NSDictionary, NSNumber, NSSize, NSString, NSURL};
    use std::ffi::c_void;

    type CF = *const c_void;

    #[repr(C)]
    struct CGImage {
        _opaque: [u8; 0],
    }

    // AppKit's initializer takes a CGImageRef, including in checked debug builds.
    unsafe impl objc2::RefEncode for CGImage {
        const ENCODING_REF: objc2::Encoding =
            objc2::Encoding::Pointer(&objc2::Encoding::Struct("CGImage", &[]));
    }

    #[link(name = "ImageIO", kind = "framework")]
    unsafe extern "C" {
        static kCGImageSourceCreateThumbnailFromImageAlways: &'static NSString;
        static kCGImageSourceCreateThumbnailWithTransform: &'static NSString;
        static kCGImageSourceThumbnailMaxPixelSize: &'static NSString;
        static kCGImagePropertyPixelWidth: &'static NSString;
        static kCGImagePropertyPixelHeight: &'static NSString;
        fn CGImageSourceCreateWithURL(url: &NSURL, options: CF) -> CF;
        fn CGImageSourceCreateWithData(data: &NSData, options: CF) -> CF;
        fn CGImageSourceCopyPropertiesAtIndex(source: CF, index: usize, options: CF) -> CF;
        fn CGImageSourceCreateThumbnailAtIndex(
            source: CF,
            index: usize,
            options: CF,
        ) -> *const CGImage;
    }

    #[link(name = "CoreFoundation", kind = "framework")]
    unsafe extern "C" {
        fn CFRelease(value: CF);
    }

    pub fn from_url(url: &NSURL) -> Option<Retained<NSImage>> {
        // ImageIO returns an owned source, released by decode.
        unsafe {
            decode(
                CGImageSourceCreateWithURL(url, std::ptr::null()),
                640,
                false,
            )
        }
    }

    pub fn from_data(data: &NSData) -> Option<Retained<NSImage>> {
        // NSData is toll-free bridged to the CFData accepted by ImageIO.
        unsafe {
            decode(
                CGImageSourceCreateWithData(data, std::ptr::null()),
                240,
                true,
            )
        }
    }

    unsafe fn decode(source: CF, pixels: u32, limit_dimensions: bool) -> Option<Retained<NSImage>> {
        if source.is_null() {
            return None;
        }
        unsafe {
            if limit_dimensions && !preview_dimensions_are_safe(source) {
                CFRelease(source);
                return None;
            }
            let yes = NSNumber::numberWithBool(true);
            let pixels = NSNumber::numberWithUnsignedInt(pixels);
            let options: Retained<NSDictionary<NSString, NSNumber>> = NSDictionary::from_slices(
                &[
                    kCGImageSourceCreateThumbnailFromImageAlways,
                    kCGImageSourceCreateThumbnailWithTransform,
                    kCGImageSourceThumbnailMaxPixelSize,
                ],
                &[&yes, &yes, &pixels],
            );
            let image = CGImageSourceCreateThumbnailAtIndex(
                source,
                0,
                (&*options as *const NSDictionary<NSString, NSNumber>).cast(),
            );
            CFRelease(source);
            if image.is_null() {
                return None;
            }
            let view =
                msg_send![NSImage::alloc(), initWithCGImage: image, size: NSSize::new(0.0, 0.0)];
            CFRelease(image.cast());
            view
        }
    }

    unsafe fn preview_dimensions_are_safe(source: CF) -> bool {
        unsafe {
            let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, std::ptr::null());
            // ImageIO provides NSNumber values for these two documented pixel properties.
            let Some(values) = properties
                .cast::<NSDictionary<NSString, NSNumber>>()
                .as_ref()
            else {
                return false;
            };
            let width = values.objectForKey(kCGImagePropertyPixelWidth);
            let height = values.objectForKey(kCGImagePropertyPixelHeight);
            CFRelease(properties);
            width.zip(height).is_some_and(|(width, height)| {
                let width = width.unsignedLongLongValue();
                let height = height.unsignedLongLongValue();
                width > 0 && height > 0 && width.saturating_mul(height) <= 8_000_000
            })
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    #[test]
    fn attachments_copy_from_allowed_roots_into_private_storage() {
        let original = Attachment::stage("receipt.txt", &b"EUR 42"[..]).unwrap();
        let path = original.path.canonicalize().unwrap();
        assert!(Attachment::open(path.clone(), &[]).is_err());
        let root = path.parent().unwrap().to_path_buf();
        let copy = Attachment::open(path.clone(), &[root]).unwrap();
        assert_ne!(copy.path.canonicalize().unwrap(), path);
        assert_eq!(fs::read(&copy.path).unwrap(), b"EUR 42");
        assert_eq!(
            copy.path.metadata().unwrap().permissions().mode() & 0o777,
            0o600
        );
        let staged = copy.path.clone();
        drop(copy);
        assert!(!staged.exists());
        assert!(path.exists());
    }
}
