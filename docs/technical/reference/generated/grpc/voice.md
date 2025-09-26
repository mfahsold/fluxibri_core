# Protocol Documentation
<a name="top"></a>

## Table of Contents

- [fluxibri/voice/voice.proto](#fluxibri_voice_voice-proto)
    - [AudioBlob](#fluxibri-voice-AudioBlob)
    - [AudioChunk](#fluxibri-voice-AudioChunk)
    - [AudioChunk.MetadataEntry](#fluxibri-voice-AudioChunk-MetadataEntry)
    - [FollowUp](#fluxibri-voice-FollowUp)
    - [HealthRequest](#fluxibri-voice-HealthRequest)
    - [HealthResponse](#fluxibri-voice-HealthResponse)
    - [IceServer](#fluxibri-voice-IceServer)
    - [LowStockNotice](#fluxibri-voice-LowStockNotice)
    - [OrderItem](#fluxibri-voice-OrderItem)
    - [ProcessVoiceOrderRequest](#fluxibri-voice-ProcessVoiceOrderRequest)
    - [ProcessVoiceOrderRequest.MetadataEntry](#fluxibri-voice-ProcessVoiceOrderRequest-MetadataEntry)
    - [ProcessVoiceOrderResponse](#fluxibri-voice-ProcessVoiceOrderResponse)
    - [ProcessVoiceOrderResponse.MetadataEntry](#fluxibri-voice-ProcessVoiceOrderResponse-MetadataEntry)
    - [SynthesizeSpeechRequest](#fluxibri-voice-SynthesizeSpeechRequest)
    - [SynthesizeSpeechResponse](#fluxibri-voice-SynthesizeSpeechResponse)
    - [TranscribeAudioRequest](#fluxibri-voice-TranscribeAudioRequest)
    - [TranscribeAudioRequest.MetadataEntry](#fluxibri-voice-TranscribeAudioRequest-MetadataEntry)
    - [TranscribeAudioResponse](#fluxibri-voice-TranscribeAudioResponse)
    - [TranscriptEvent](#fluxibri-voice-TranscriptEvent)
    - [TranscriptEvent.MetadataEntry](#fluxibri-voice-TranscriptEvent-MetadataEntry)
    - [WakeEvent](#fluxibri-voice-WakeEvent)
    - [WakeEventsRequest](#fluxibri-voice-WakeEventsRequest)
    - [WebRTCAnswer](#fluxibri-voice-WebRTCAnswer)
    - [WebRTCAnswer.MetadataEntry](#fluxibri-voice-WebRTCAnswer-MetadataEntry)
    - [WebRTCOffer](#fluxibri-voice-WebRTCOffer)
    - [WebRTCOffer.MetadataEntry](#fluxibri-voice-WebRTCOffer-MetadataEntry)
  
    - [AudioEncoding](#fluxibri-voice-AudioEncoding)
  
    - [VoiceService](#fluxibri-voice-VoiceService)
  
- [Scalar Value Types](#scalar-value-types)



<a name="fluxibri_voice_voice-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## fluxibri/voice/voice.proto



<a name="fluxibri-voice-AudioBlob"></a>

### AudioBlob



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [bytes](#bytes) |  | Raw audio bytes (WAV if encoding=LINEAR16) |
| encoding | [AudioEncoding](#fluxibri-voice-AudioEncoding) |  |  |
| sample_rate_hz | [int32](#int32) |  | e.g., 16000 |
| channels | [int32](#int32) |  | e.g., 1 (mono) |






<a name="fluxibri-voice-AudioChunk"></a>

### AudioChunk
Streaming audio payload and transcript events


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| data | [bytes](#bytes) |  | raw audio bytes (WAV if LINEAR16) |
| seq | [int64](#int64) |  | monotonically increasing sequence |
| last | [bool](#bool) |  | true if this is the final chunk |
| sample_rate_hz | [int32](#int32) |  | e.g., 16000 |
| channels | [int32](#int32) |  | e.g., 1 (mono) |
| conversation_id | [string](#string) |  | optional: cross-transport correlation ID |
| language_hint | [string](#string) |  | optional: ISO language hint from client |
| source | [string](#string) |  | optional: kiosk/mobile/browser identifier |
| agent_id | [string](#string) |  | optional: agent instance identifier |
| mime_type | [string](#string) |  | optional: declared audio content type |
| metadata | [AudioChunk.MetadataEntry](#fluxibri-voice-AudioChunk-MetadataEntry) | repeated | optional: free-form key/value pairs |
| session_id | [string](#string) |  | optional: server-assigned session identifier |






<a name="fluxibri-voice-AudioChunk-MetadataEntry"></a>

### AudioChunk.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-voice-FollowUp"></a>

### FollowUp



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| prompt_id | [string](#string) |  |  |
| prompt_text | [string](#string) |  |  |






<a name="fluxibri-voice-HealthRequest"></a>

### HealthRequest







<a name="fluxibri-voice-HealthResponse"></a>

### HealthResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ready | [bool](#bool) |  | overall readiness |
| stt_ready | [bool](#bool) |  | whisper.cpp model available |
| vad_ready | [bool](#bool) |  | VAD engine available |
| tts_ready | [bool](#bool) |  | piper voice available |
| translate_ready | [bool](#bool) |  | argos models available (optional) |
| message | [string](#string) |  | diagnostic summary |






<a name="fluxibri-voice-IceServer"></a>

### IceServer



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| urls | [string](#string) | repeated | e.g., stun:stun.l.google.com:19302 |
| username | [string](#string) |  |  |
| credential | [string](#string) |  |  |






<a name="fluxibri-voice-LowStockNotice"></a>

### LowStockNotice



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| item_id | [string](#string) |  |  |
| item_name | [string](#string) |  |  |
| remaining_quantity | [int32](#int32) |  |  |






<a name="fluxibri-voice-OrderItem"></a>

### OrderItem



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| item_id | [string](#string) |  |  |
| name | [string](#string) |  |  |
| quantity | [int32](#int32) |  |  |
| confidence | [float](#float) |  | 0..1 |






<a name="fluxibri-voice-ProcessVoiceOrderRequest"></a>

### ProcessVoiceOrderRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| audio | [AudioBlob](#fluxibri-voice-AudioBlob) |  |  |
| conversation_id | [string](#string) |  |  |
| location_id | [string](#string) |  |  |
| enable_tts | [bool](#bool) |  |  |
| source | [string](#string) |  | optional: kiosk/mobile/browser identifier |
| agent_id | [string](#string) |  | optional: agent instance identifier |
| mime_type | [string](#string) |  | optional: declared audio content type |
| metadata | [ProcessVoiceOrderRequest.MetadataEntry](#fluxibri-voice-ProcessVoiceOrderRequest-MetadataEntry) | repeated | optional: free-form key/value pairs |
| language_hint | [string](#string) |  | optional BCP-47 code for STT biasing |
| session_id | [string](#string) |  | optional: reuse streaming session identifier |






<a name="fluxibri-voice-ProcessVoiceOrderRequest-MetadataEntry"></a>

### ProcessVoiceOrderRequest.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-voice-ProcessVoiceOrderResponse"></a>

### ProcessVoiceOrderResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| transcript | [string](#string) |  | raw transcript from STT |
| parsed_text | [string](#string) |  | text used for parsing (after translate) |
| items | [OrderItem](#fluxibri-voice-OrderItem) | repeated | structured order |
| needs_clarification | [bool](#bool) |  | true if a follow-up is needed |
| prompt | [string](#string) |  | suggested follow-up prompt |
| tts | [AudioBlob](#fluxibri-voice-AudioBlob) |  | optional confirmation audio |
| parse_confidence_avg | [float](#float) |  | 0..1 |
| parse_confidence_min | [float](#float) |  | 0..1 |
| followup_prompt | [FollowUp](#fluxibri-voice-FollowUp) |  |  |
| low_stock_notices | [LowStockNotice](#fluxibri-voice-LowStockNotice) | repeated |  |
| metadata | [ProcessVoiceOrderResponse.MetadataEntry](#fluxibri-voice-ProcessVoiceOrderResponse-MetadataEntry) | repeated | optional: pipeline diagnostics |
| session_id | [string](#string) |  | echoes streaming session identifier |






<a name="fluxibri-voice-ProcessVoiceOrderResponse-MetadataEntry"></a>

### ProcessVoiceOrderResponse.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-voice-SynthesizeSpeechRequest"></a>

### SynthesizeSpeechRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| text | [string](#string) |  |  |
| language | [string](#string) |  | BCP-47 code, e.g., &#34;de_DE&#34; |
| voice | [string](#string) |  | engine-specific voice name |
| sample_rate_hz | [int32](#int32) |  | desired output rate |






<a name="fluxibri-voice-SynthesizeSpeechResponse"></a>

### SynthesizeSpeechResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| audio | [AudioBlob](#fluxibri-voice-AudioBlob) |  | WAV audio returned |
| latency_ms | [int64](#int64) |  |  |






<a name="fluxibri-voice-TranscribeAudioRequest"></a>

### TranscribeAudioRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| audio | [AudioBlob](#fluxibri-voice-AudioBlob) |  |  |
| conversation_id | [string](#string) |  |  |
| location_id | [string](#string) |  |  |
| hint_language | [string](#string) |  | **Deprecated.** optional BCP-47 code, e.g., &#34;de&#34; or &#34;en&#34; |
| source | [string](#string) |  | optional: kiosk/mobile/browser identifier |
| agent_id | [string](#string) |  | optional: agent instance identifier |
| mime_type | [string](#string) |  | optional: declared audio content type |
| metadata | [TranscribeAudioRequest.MetadataEntry](#fluxibri-voice-TranscribeAudioRequest-MetadataEntry) | repeated | optional: free-form key/value pairs |
| language_hint | [string](#string) |  | optional BCP-47 code; preferred over hint_language |






<a name="fluxibri-voice-TranscribeAudioRequest-MetadataEntry"></a>

### TranscribeAudioRequest.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-voice-TranscribeAudioResponse"></a>

### TranscribeAudioResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| transcript | [string](#string) |  |  |
| detected_language | [string](#string) |  | BCP-47 code |
| confidence | [float](#float) |  | 0..1 |
| latency_ms | [int64](#int64) |  |  |






<a name="fluxibri-voice-TranscriptEvent"></a>

### TranscriptEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| text | [string](#string) |  | partial or final transcript text |
| final | [bool](#bool) |  | true when the segment/utterance is final |
| start | [float](#float) |  | optional: segment start |
| end | [float](#float) |  | optional: segment end |
| conversation_id | [string](#string) |  | echoes the conversation/session id |
| language | [string](#string) |  | detected or hinted ISO language code |
| session_id | [string](#string) |  | optional: server-assigned session identifier |
| metadata | [TranscriptEvent.MetadataEntry](#fluxibri-voice-TranscriptEvent-MetadataEntry) | repeated | optional: arbitrary event metadata |
| agent_id | [string](#string) |  | optional: emitting agent identifier |






<a name="fluxibri-voice-TranscriptEvent-MetadataEntry"></a>

### TranscriptEvent.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-voice-WakeEvent"></a>

### WakeEvent



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| unix_ms | [int64](#int64) |  | event timestamp in ms |
| source | [string](#string) |  | source path or identifier |
| kind | [string](#string) |  | implementation kind (e.g., &#34;file&#34;) |






<a name="fluxibri-voice-WakeEventsRequest"></a>

### WakeEventsRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| since_last | [bool](#bool) |  | if true, only emit when a new event occurs |






<a name="fluxibri-voice-WebRTCAnswer"></a>

### WebRTCAnswer



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| sdp | [string](#string) |  |  |
| session_id | [string](#string) |  |  |
| ice_servers | [IceServer](#fluxibri-voice-IceServer) | repeated |  |
| metadata | [WebRTCAnswer.MetadataEntry](#fluxibri-voice-WebRTCAnswer-MetadataEntry) | repeated |  |
| use_legacy_pipeline | [bool](#bool) |  | true if the server fell back to the legacy WAV pipeline |
| conversation_id | [string](#string) |  |  |






<a name="fluxibri-voice-WebRTCAnswer-MetadataEntry"></a>

### WebRTCAnswer.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-voice-WebRTCOffer"></a>

### WebRTCOffer
WebRTC signaling payloads (SDP text).


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| sdp | [string](#string) |  |  |
| source | [string](#string) |  |  |
| agent_id | [string](#string) |  |  |
| mime_type | [string](#string) |  |  |
| metadata | [WebRTCOffer.MetadataEntry](#fluxibri-voice-WebRTCOffer-MetadataEntry) | repeated |  |
| conversation_id | [string](#string) |  |  |
| session_id | [string](#string) |  |  |






<a name="fluxibri-voice-WebRTCOffer-MetadataEntry"></a>

### WebRTCOffer.MetadataEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |





 


<a name="fluxibri-voice-AudioEncoding"></a>

### AudioEncoding


| Name | Number | Description |
| ---- | ------ | ----------- |
| AUDIO_ENCODING_UNSPECIFIED | 0 |  |
| AUDIO_ENCODING_LINEAR16 | 1 | 16-bit PCM WAV |


 

 


<a name="fluxibri-voice-VoiceService"></a>

### VoiceService
VoiceService exposes offline-first STT, TTS and a higher-level
voice-order pipeline for kiosk-like domains.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| TranscribeAudio | [TranscribeAudioRequest](#fluxibri-voice-TranscribeAudioRequest) | [TranscribeAudioResponse](#fluxibri-voice-TranscribeAudioResponse) | TranscribeAudio performs offline STT on a single audio blob. |
| SynthesizeSpeech | [SynthesizeSpeechRequest](#fluxibri-voice-SynthesizeSpeechRequest) | [SynthesizeSpeechResponse](#fluxibri-voice-SynthesizeSpeechResponse) | SynthesizeSpeech performs offline TTS and returns a WAV clip. |
| ProcessVoiceOrder | [ProcessVoiceOrderRequest](#fluxibri-voice-ProcessVoiceOrderRequest) | [ProcessVoiceOrderResponse](#fluxibri-voice-ProcessVoiceOrderResponse) | ProcessVoiceOrder runs the full pipeline: STT -&gt; (optional) translate -&gt; grammar-first parse -&gt; (optional) LLM fallback -&gt; (optional) TTS confirmation. |
| Health | [HealthRequest](#fluxibri-voice-HealthRequest) | [HealthResponse](#fluxibri-voice-HealthResponse) | Health indicates readiness of underlying engines and model presence. |
| TranscribeStream | [AudioChunk](#fluxibri-voice-AudioChunk) stream | [TranscriptEvent](#fluxibri-voice-TranscriptEvent) stream | --- Streaming (v2) --- Low-latency duplex streaming STT: clients push small audio chunks and receive partial transcripts until finalization. |
| SynthesizeStream | [SynthesizeSpeechRequest](#fluxibri-voice-SynthesizeSpeechRequest) | [AudioChunk](#fluxibri-voice-AudioChunk) stream | Server-streamed TTS: returns WAV chunks as they are synthesized. |
| WakeEvents | [WakeEventsRequest](#fluxibri-voice-WakeEventsRequest) | [WakeEvent](#fluxibri-voice-WakeEvent) stream | Wake events stream: emits wake timestamps and sources for dashboards/UIs. |
| NegotiateWebRTC | [WebRTCOffer](#fluxibri-voice-WebRTCOffer) | [WebRTCAnswer](#fluxibri-voice-WebRTCAnswer) | WebRTC SDP negotiation via gRPC (optional; alternative to HTTP signaling). Clients send a browser SDP offer and receive an SDP answer. Implementations may keep the underlying PeerConnection alive internally. The returned session_id can be used for diagnostics or optional teardown in future RPCs. |

 



## Scalar Value Types

| .proto Type | Notes | C++ | Java | Python | Go | C# | PHP | Ruby |
| ----------- | ----- | --- | ---- | ------ | -- | -- | --- | ---- |
| <a name="double" /> double |  | double | double | float | float64 | double | float | Float |
| <a name="float" /> float |  | float | float | float | float32 | float | float | Float |
| <a name="int32" /> int32 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint32 instead. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="int64" /> int64 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint64 instead. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="uint32" /> uint32 | Uses variable-length encoding. | uint32 | int | int/long | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="uint64" /> uint64 | Uses variable-length encoding. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum or Fixnum (as required) |
| <a name="sint32" /> sint32 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int32s. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sint64" /> sint64 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int64s. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="fixed32" /> fixed32 | Always four bytes. More efficient than uint32 if values are often greater than 2^28. | uint32 | int | int | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="fixed64" /> fixed64 | Always eight bytes. More efficient than uint64 if values are often greater than 2^56. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum |
| <a name="sfixed32" /> sfixed32 | Always four bytes. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sfixed64" /> sfixed64 | Always eight bytes. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="bool" /> bool |  | bool | boolean | boolean | bool | bool | boolean | TrueClass/FalseClass |
| <a name="string" /> string | A string must always contain UTF-8 encoded or 7-bit ASCII text. | string | String | str/unicode | string | string | string | String (UTF-8) |
| <a name="bytes" /> bytes | May contain any arbitrary sequence of bytes. | string | ByteString | str | []byte | ByteString | string | String (ASCII-8BIT) |

