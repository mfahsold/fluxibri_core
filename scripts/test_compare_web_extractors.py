import builtins
import json
import os
from pathlib import Path
import tempfile
import types
import unittest
from unittest import mock

import compare_web_extractors as panel


class ExtractorPanelTest(unittest.TestCase):
    def test_incompatible_optional_module_is_reported_unavailable(self):
        original_import = builtins.__import__
        def broken_import(name, *args, **kwargs):
            if name in ('webxtract', 'trafilatura'):
                raise SyntaxError('private package path')
            return original_import(name, *args, **kwargs)
        with mock.patch('builtins.__import__', side_effect=broken_import):
            with self.assertLogs('compare_web_extractors', level='WARNING') as logs:
                self.assertIsNone(panel._load_candidate('webxtract'))
                self.assertIsNone(panel._load_candidate('trafilatura'))
        self.assertEqual(len(logs.output), 2)
        self.assertNotIn('private package path', '\n'.join(logs.output))
        with mock.patch.object(panel, 'tools', None):
            self.assertIsNone(panel._load_candidate('stdlib'))

    def test_webxtract_uses_its_packaged_checkpoint_not_environment(self):
        extract = mock.Mock(return_value=types.SimpleNamespace(
            body_text="text", is_article=True, title=None, authors=[], published_at=None))
        module = types.SimpleNamespace(__file__="/example/package/webxtract/__init__.py", extract=extract)
        with mock.patch.dict('sys.modules', {'webxtract': module}), \
             mock.patch.dict('os.environ', {'WEBXTRACT_CHECKPOINT': '/untrusted/file'}):
            panel._load_candidate('webxtract')('<p>text</p>', '')
        self.assertEqual(extract.call_args.kwargs['bundle_path'],
                         Path('/example/package/webxtract/tiny.bin'))

    def test_comparison_counts_required_and_noise_and_unavailable(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'sample.html').write_text('<html><body><p>Useful evidence</p><nav>Sign in</nav></body></html>', encoding='utf-8')
            (folder / 'cases.json').write_text(json.dumps({'cases': [{
                'id': 'case', 'html': 'sample.html', 'contains': ['Useful evidence', 'absent phrase'],
                'excludes': ['Sign in'], 'title': 'A title',
            }]}), encoding='utf-8')
            def candidate(name):
                if name == 'webxtract':
                    return None
                return lambda html, url: {'body': 'Useful evidence Sign in', 'title': 'A title'}
            with mock.patch.object(panel, '_load_candidate', side_effect=candidate):
                result = panel.compare(folder / 'cases.json', repeats=2)
            self.assertFalse(result['candidates']['webxtract']['available'])
            case = result['candidates']['stdlib']['cases'][0]
            self.assertEqual((case['required_found'], case['required_total']), (1, 2))
            self.assertEqual(case['excluded_found'], 1)
            self.assertTrue(case['metadata']['title'])
            self.assertNotIn('Useful evidence', json.dumps(result))

    def test_failing_extractor_is_isolated_and_paths_cannot_escape(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'sample.html').write_text('<p>x</p>', encoding='utf-8')
            manifest = folder / 'cases.json'
            manifest.write_text(json.dumps({'cases': [{'id': 'one', 'html': 'sample.html'}]}), encoding='utf-8')
            def candidate(name):
                def parse(html, url):
                    if name == 'webxtract':
                        raise ValueError('private contents')
                    return {'body': 'x'}
                return parse
            with mock.patch.object(panel, '_load_candidate', side_effect=candidate):
                result = panel.compare(manifest, repeats=1)
            self.assertEqual(result['candidates']['webxtract']['cases'][0]['error'], 'ValueError')
            self.assertTrue(result['candidates']['stdlib']['cases'][0]['ok'])
            self.assertNotIn('private contents', json.dumps(result))
            manifest.write_text(json.dumps({'cases': [{'id': 'one', 'html': '../outside.html'}]}), encoding='utf-8')
            with self.assertRaises(ValueError):
                panel.compare(manifest)

    def test_truncation_and_article_classification_are_reported(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            original = b"x" * (panel.MAX_BYTES + 123)
            (folder / 'large.html').write_bytes(original)
            (folder / 'short.html').write_bytes(b'<p>short</p>')
            manifest = folder / 'cases.json'
            manifest.write_text(json.dumps({'cases': [
                {'id': 'large', 'html': 'large.html'},
                {'id': 'short', 'html': 'short.html'},
            ]}), encoding='utf-8')
            def candidate(name):
                return lambda html, url: {'body': html, 'is_article': False}
            with mock.patch.object(panel, '_load_candidate', side_effect=candidate):
                result = panel.compare(manifest, repeats=1)
            large, short = result['candidates']['webxtract']['cases']
            self.assertEqual(large['input_original_bytes'], len(original))
            self.assertEqual(large['input_bytes'], panel.MAX_BYTES)
            self.assertTrue(large['input_truncated'])
            self.assertIs(large['is_article'], False)
            self.assertEqual(short['input_original_bytes'], len(b'<p>short</p>'))
            self.assertFalse(short['input_truncated'])

    def test_charset_matches_fetch_and_adapter_uses_existing_fallback(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'latin.html').write_bytes('<p>Grüße aus Köln</p>'.encode('latin-1'))
            (folder / 'cases.json').write_text(json.dumps({'cases': [
                {'id': 'latin', 'html': 'latin.html', 'charset': 'iso-8859-1',
                 'contains': ['Grüße aus Köln']},
            ]}), encoding='utf-8')
            fallback = mock.Mock()
            fallback.extract.return_value = 'Grüße aus Köln'
            with mock.patch.dict('os.environ', {'FLUXIBRI_WEB_EXTRACTOR': 'original'}), \
                 mock.patch('fluxibri.webxtract_bridge.extract_article', return_value=None) as bridge, \
                 mock.patch.object(panel.tools, 'trafilatura', fallback):
                result = panel.compare(folder / 'cases.json', repeats=1, include_fluxibri=True)
                self.assertEqual(os.environ['FLUXIBRI_WEB_EXTRACTOR'], 'original')
            item = result['candidates']['fluxibri-webxtract']['cases'][0]
            self.assertEqual(item['required_found'], 1)
            self.assertEqual(item['charset'], 'iso-8859-1')
            self.assertGreater(item['decoded_utf8_bytes'], item['input_bytes'])
            self.assertEqual(item['body_char_limit'], 1500)
            self.assertFalse(item['used_webxtract'])
            self.assertGreaterEqual(bridge.call_count, 2)
            self.assertGreaterEqual(fallback.extract.call_count, 2)

    def test_unknown_charset_uses_utf8_like_fetch(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'page.html').write_text('<p>Grüße</p>', encoding='utf-8')
            (folder / 'cases.json').write_text(json.dumps({'cases': [
                {'id': 'unknown', 'html': 'page.html', 'charset': 'not-a-codec'}
            ]}), encoding='utf-8')
            with mock.patch.object(panel, '_load_candidate', return_value=lambda html, url: {'body': html}):
                result = panel.compare(folder / 'cases.json', repeats=1)
            self.assertEqual(result['candidates']['stdlib']['cases'][0]['charset'], 'utf-8')

    def test_fluxibri_candidate_success_skips_fallback(self):
        candidate = panel._load_candidate('fluxibri-webxtract')
        fallback = mock.Mock()
        with mock.patch('fluxibri.webxtract_bridge.extract_article', return_value='Article body') as bridge, \
             mock.patch.object(panel.tools, 'trafilatura', fallback), \
             mock.patch.dict('os.environ', {'FLUXIBRI_WEB_EXTRACTOR': 'original'}):
            result = candidate('<p>source</p>', 'https://example.org/article')
            self.assertEqual(os.environ['FLUXIBRI_WEB_EXTRACTOR'], 'original')
        self.assertEqual(result['body'], 'Article body')
        self.assertTrue(result['used_webxtract'])
        bridge.assert_called_once_with('<p>source</p>', url='https://example.org/article')
        fallback.extract.assert_not_called()

    def test_fluxibri_baseline_disables_opt_in_and_restores_environment(self):
        candidate = panel._load_candidate('fluxibri-baseline')
        fallback = mock.Mock()
        fallback.extract.return_value = 'Baseline text'
        with mock.patch('fluxibri.webxtract_bridge.extract_article') as bridge, \
             mock.patch.object(panel.tools, 'trafilatura', fallback), \
             mock.patch.dict('os.environ', {'FLUXIBRI_WEB_EXTRACTOR': 'webxtract'}):
            result = candidate('<p>source</p>', 'https://example.org/article')
            self.assertEqual(os.environ['FLUXIBRI_WEB_EXTRACTOR'], 'webxtract')
        self.assertEqual(result['body'], 'Baseline text')
        bridge.assert_not_called()
        fallback.extract.assert_called_once()


if __name__ == '__main__':
    unittest.main()
