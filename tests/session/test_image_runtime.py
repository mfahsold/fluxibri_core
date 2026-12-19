import unittest

from fluxibri.image_runtime import image_request


class TestImageRequest(unittest.TestCase):
    def _base(self, **overrides):
        data = {"prompt": "a blue robot", "width": 512, "height": 512}
        data.update(overrides)
        return data

    def test_generate_accepts_known_fields(self):
        data = self._base(model="pixelart", seed=42)
        self.assertEqual(image_request("generate", data), data)

    def test_allows_extension_fields(self):
        data = self._base(palette=16, target="1024x1024", cutout=True)
        out = image_request("generate", data)
        self.assertEqual(out["palette"], 16)
        self.assertEqual(out["target"], "1024x1024")
        self.assertTrue(out["cutout"])

    def test_rejects_unknown_field_when_strict(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(palette=16), allow_extra=False)

    def test_rejects_oversized_extra_string(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(note="x" * 5000))

    def test_rejects_bad_extra_type(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(bad=object()))

    def test_rejects_bad_prompt(self):
        with self.assertRaises(ValueError):
            image_request("generate", {"prompt": "", "width": 512, "height": 512})

    def test_rejects_bad_size(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(width=513))

    def test_rejects_bad_seed(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(seed=-1))

    def test_edit_requires_image(self):
        with self.assertRaises(ValueError):
            image_request("edit", self._base())

    def test_generate_rejects_image_field(self):
        with self.assertRaises(ValueError):
            image_request("generate", self._base(image="abc"))


if __name__ == "__main__":
    unittest.main()
