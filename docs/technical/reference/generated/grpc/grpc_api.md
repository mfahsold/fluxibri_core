# Protocol Documentation
<a name="top"></a>

## Table of Contents

- [fluxibri/orchestrator/grpc_api.proto](#fluxibri_orchestrator_grpc_api-proto)
    - [APICallRequest](#fluxibri-orchestrator-APICallRequest)
    - [APICallRequest.HeadersEntry](#fluxibri-orchestrator-APICallRequest-HeadersEntry)
    - [APICallResponse](#fluxibri-orchestrator-APICallResponse)
    - [ActiveSinceRequest](#fluxibri-orchestrator-ActiveSinceRequest)
    - [BackchannelRequest](#fluxibri-orchestrator-BackchannelRequest)
    - [BackchannelResponse](#fluxibri-orchestrator-BackchannelResponse)
    - [DeleteNodeReply](#fluxibri-orchestrator-DeleteNodeReply)
    - [DeleteNodeRequest](#fluxibri-orchestrator-DeleteNodeRequest)
    - [Document](#fluxibri-orchestrator-Document)
    - [GenerateRequest](#fluxibri-orchestrator-GenerateRequest)
    - [GenerateResponse](#fluxibri-orchestrator-GenerateResponse)
    - [GetHardwareInfoRequest](#fluxibri-orchestrator-GetHardwareInfoRequest)
    - [HardwareInfo](#fluxibri-orchestrator-HardwareInfo)
    - [ListHardwareInfoReply](#fluxibri-orchestrator-ListHardwareInfoReply)
    - [ListHardwareInfoReply.InfoEntry](#fluxibri-orchestrator-ListHardwareInfoReply-InfoEntry)
    - [ListHardwareInfoRequest](#fluxibri-orchestrator-ListHardwareInfoRequest)
    - [ListNodesReply](#fluxibri-orchestrator-ListNodesReply)
    - [ListNodesRequest](#fluxibri-orchestrator-ListNodesRequest)
    - [NodeHeartbeatReply](#fluxibri-orchestrator-NodeHeartbeatReply)
    - [NodeHeartbeatRequest](#fluxibri-orchestrator-NodeHeartbeatRequest)
    - [NodeInfo](#fluxibri-orchestrator-NodeInfo)
    - [PingReply](#fluxibri-orchestrator-PingReply)
    - [PingRequest](#fluxibri-orchestrator-PingRequest)
    - [QueryRequest](#fluxibri-orchestrator-QueryRequest)
    - [QueryResponse](#fluxibri-orchestrator-QueryResponse)
    - [RegisterNodeReply](#fluxibri-orchestrator-RegisterNodeReply)
    - [RegisterNodeRequest](#fluxibri-orchestrator-RegisterNodeRequest)
    - [RetrievalRequest](#fluxibri-orchestrator-RetrievalRequest)
    - [RetrievalResponse](#fluxibri-orchestrator-RetrievalResponse)
    - [SetEnergyModeReply](#fluxibri-orchestrator-SetEnergyModeReply)
    - [SetEnergyModeRequest](#fluxibri-orchestrator-SetEnergyModeRequest)
    - [TranscribeRequest](#fluxibri-orchestrator-TranscribeRequest)
    - [TranscribeResponse](#fluxibri-orchestrator-TranscribeResponse)
    - [TranscriptSegment](#fluxibri-orchestrator-TranscriptSegment)
    - [UpdateHardwareInfoRequest](#fluxibri-orchestrator-UpdateHardwareInfoRequest)
    - [WakeWorkerReply](#fluxibri-orchestrator-WakeWorkerReply)
    - [WakeWorkerRequest](#fluxibri-orchestrator-WakeWorkerRequest)
  
    - [File-level Extensions](#fluxibri_orchestrator_grpc_api-proto-extensions)
  
    - [APIFetcher](#fluxibri-orchestrator-APIFetcher)
    - [BackchannelService](#fluxibri-orchestrator-BackchannelService)
    - [LLMService](#fluxibri-orchestrator-LLMService)
    - [NodeRegistry](#fluxibri-orchestrator-NodeRegistry)
    - [Orchestrator](#fluxibri-orchestrator-Orchestrator)
    - [Retriever](#fluxibri-orchestrator-Retriever)
  
- [Scalar Value Types](#scalar-value-types)



<a name="fluxibri_orchestrator_grpc_api-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## fluxibri/orchestrator/grpc_api.proto



<a name="fluxibri-orchestrator-APICallRequest"></a>

### APICallRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| url | [string](#string) |  | full URL to request |
| method | [string](#string) |  | HTTP method, default GET |
| headers | [APICallRequest.HeadersEntry](#fluxibri-orchestrator-APICallRequest-HeadersEntry) | repeated | optional headers |






<a name="fluxibri-orchestrator-APICallRequest-HeadersEntry"></a>

### APICallRequest.HeadersEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [string](#string) |  |  |






<a name="fluxibri-orchestrator-APICallResponse"></a>

### APICallResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| status | [int32](#int32) |  | HTTP status code |
| body | [bytes](#bytes) |  | response body |






<a name="fluxibri-orchestrator-ActiveSinceRequest"></a>

### ActiveSinceRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| seconds | [int64](#int64) |  | return nodes with a heartbeat not older than this many seconds |






<a name="fluxibri-orchestrator-BackchannelRequest"></a>

### BackchannelRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| job_id | [string](#string) |  | reference to the running job |
| query_text | [string](#string) |  | text for another retrieval step |
| top_k | [int32](#int32) |  | number of requested documents |






<a name="fluxibri-orchestrator-BackchannelResponse"></a>

### BackchannelResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| job_id | [string](#string) |  | mirrors the request |
| results | [Document](#fluxibri-orchestrator-Document) | repeated | fresh context snippets |






<a name="fluxibri-orchestrator-DeleteNodeReply"></a>

### DeleteNodeReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ok | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-DeleteNodeRequest"></a>

### DeleteNodeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |






<a name="fluxibri-orchestrator-Document"></a>

### Document
Structure of a document (context)


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| doc_id | [string](#string) |  | document ID or source |
| content | [string](#string) |  | text snippet |
| metadata | [string](#string) |  | metadata (e.g. title, score, optional) |






<a name="fluxibri-orchestrator-GenerateRequest"></a>

### GenerateRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| prompt | [string](#string) |  |  |
| max_tokens | [int32](#int32) |  |  |
| temperature | [float](#float) |  |  |
| translate | [bool](#bool) |  | whether the orchestrator should translate the prompt before retrying retrieval |
| role | [string](#string) |  |  |






<a name="fluxibri-orchestrator-GenerateResponse"></a>

### GenerateResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| output_text | [string](#string) |  |  |
| eos | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-GetHardwareInfoRequest"></a>

### GetHardwareInfoRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |






<a name="fluxibri-orchestrator-HardwareInfo"></a>

### HardwareInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| cores | [int32](#int32) |  |  |
| memory_gb | [int32](#int32) |  |  |
| has_gpu | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-ListHardwareInfoReply"></a>

### ListHardwareInfoReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| info | [ListHardwareInfoReply.InfoEntry](#fluxibri-orchestrator-ListHardwareInfoReply-InfoEntry) | repeated |  |






<a name="fluxibri-orchestrator-ListHardwareInfoReply-InfoEntry"></a>

### ListHardwareInfoReply.InfoEntry



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| key | [string](#string) |  |  |
| value | [HardwareInfo](#fluxibri-orchestrator-HardwareInfo) |  |  |






<a name="fluxibri-orchestrator-ListHardwareInfoRequest"></a>

### ListHardwareInfoRequest







<a name="fluxibri-orchestrator-ListNodesReply"></a>

### ListNodesReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| nodes | [NodeInfo](#fluxibri-orchestrator-NodeInfo) | repeated |  |






<a name="fluxibri-orchestrator-ListNodesRequest"></a>

### ListNodesRequest







<a name="fluxibri-orchestrator-NodeHeartbeatReply"></a>

### NodeHeartbeatReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ok | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-NodeHeartbeatRequest"></a>

### NodeHeartbeatRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |






<a name="fluxibri-orchestrator-NodeInfo"></a>

### NodeInfo



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| ip | [string](#string) |  |  |
| mac | [string](#string) |  |  |
| tier | [string](#string) |  | node scheduling tier (pico/micro/small/big) |
| models | [string](#string) | repeated | advertised model identifiers |
| warm_cache | [bool](#bool) |  | whether model/context caches are primed |






<a name="fluxibri-orchestrator-PingReply"></a>

### PingReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| msg | [string](#string) |  |  |






<a name="fluxibri-orchestrator-PingRequest"></a>

### PingRequest







<a name="fluxibri-orchestrator-QueryRequest"></a>

### QueryRequest
Request from the client to the orchestrator


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| session_id | [string](#string) |  | user session ID for memory purposes |
| query_text | [string](#string) |  | user question |
| top_k | [int32](#int32) |  | number of context documents requested |






<a name="fluxibri-orchestrator-QueryResponse"></a>

### QueryResponse
Response from the orchestrator to the client


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| answer_text | [string](#string) |  | final LLM answer |
| retrieved_docs | [Document](#fluxibri-orchestrator-Document) | repeated | optional return of document context |






<a name="fluxibri-orchestrator-RegisterNodeReply"></a>

### RegisterNodeReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ok | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-RegisterNodeRequest"></a>

### RegisterNodeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| ip | [string](#string) |  |  |
| mac | [string](#string) |  |  |
| tier | [string](#string) |  | node scheduling tier |
| models | [string](#string) | repeated | advertised model identifiers |
| warm_cache | [bool](#bool) |  | true when caches are warmed |






<a name="fluxibri-orchestrator-RetrievalRequest"></a>

### RetrievalRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| query_text | [string](#string) |  |  |
| top_k | [int32](#int32) |  |  |






<a name="fluxibri-orchestrator-RetrievalResponse"></a>

### RetrievalResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| results | [Document](#fluxibri-orchestrator-Document) | repeated |  |






<a name="fluxibri-orchestrator-SetEnergyModeReply"></a>

### SetEnergyModeReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ok | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-SetEnergyModeRequest"></a>

### SetEnergyModeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| mode | [string](#string) |  |  |






<a name="fluxibri-orchestrator-TranscribeRequest"></a>

### TranscribeRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| audio_path | [string](#string) |  |  |
| language | [string](#string) |  |  |
| sample_rate | [int32](#int32) |  |  |
| channels | [int32](#int32) |  |  |
| prompt | [string](#string) |  |  |






<a name="fluxibri-orchestrator-TranscribeResponse"></a>

### TranscribeResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| transcript | [string](#string) |  |  |
| segments | [TranscriptSegment](#fluxibri-orchestrator-TranscriptSegment) | repeated |  |






<a name="fluxibri-orchestrator-TranscriptSegment"></a>

### TranscriptSegment



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| start | [float](#float) |  |  |
| end | [float](#float) |  |  |
| text | [string](#string) |  |  |






<a name="fluxibri-orchestrator-UpdateHardwareInfoRequest"></a>

### UpdateHardwareInfoRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| name | [string](#string) |  |  |
| info | [HardwareInfo](#fluxibri-orchestrator-HardwareInfo) |  |  |






<a name="fluxibri-orchestrator-WakeWorkerReply"></a>

### WakeWorkerReply



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| awake | [bool](#bool) |  |  |






<a name="fluxibri-orchestrator-WakeWorkerRequest"></a>

### WakeWorkerRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| ip | [string](#string) |  |  |
| mac | [string](#string) |  |  |





 

 


<a name="fluxibri_orchestrator_grpc_api-proto-extensions"></a>

### File-level Extensions
| Extension | Type | Base | Number | Description |
| --------- | ---- | ---- | ------ | ----------- |
| pact_contract | string | .google.protobuf.ServiceOptions | 50001 |  |

 


<a name="fluxibri-orchestrator-APIFetcher"></a>

### APIFetcher


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Fetch | [APICallRequest](#fluxibri-orchestrator-APICallRequest) | [APICallResponse](#fluxibri-orchestrator-APICallResponse) |  |


<a name="fluxibri-orchestrator-BackchannelService"></a>

### BackchannelService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Backchannel | [BackchannelRequest](#fluxibri-orchestrator-BackchannelRequest) stream | [BackchannelResponse](#fluxibri-orchestrator-BackchannelResponse) stream |  |


<a name="fluxibri-orchestrator-LLMService"></a>

### LLMService


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Generate | [GenerateRequest](#fluxibri-orchestrator-GenerateRequest) | [GenerateResponse](#fluxibri-orchestrator-GenerateResponse) |  |
| GenerateStream | [GenerateRequest](#fluxibri-orchestrator-GenerateRequest) | [GenerateResponse](#fluxibri-orchestrator-GenerateResponse) stream |  |
| Transcribe | [TranscribeRequest](#fluxibri-orchestrator-TranscribeRequest) | [TranscribeResponse](#fluxibri-orchestrator-TranscribeResponse) |  |
| Ping | [PingRequest](#fluxibri-orchestrator-PingRequest) | [PingReply](#fluxibri-orchestrator-PingReply) |  |
| WakeWorker | [WakeWorkerRequest](#fluxibri-orchestrator-WakeWorkerRequest) | [WakeWorkerReply](#fluxibri-orchestrator-WakeWorkerReply) |  |
| SetEnergyMode | [SetEnergyModeRequest](#fluxibri-orchestrator-SetEnergyModeRequest) | [SetEnergyModeReply](#fluxibri-orchestrator-SetEnergyModeReply) |  |


<a name="fluxibri-orchestrator-NodeRegistry"></a>

### NodeRegistry


| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| RegisterNode | [RegisterNodeRequest](#fluxibri-orchestrator-RegisterNodeRequest) | [RegisterNodeReply](#fluxibri-orchestrator-RegisterNodeReply) |  |
| ListNodes | [ListNodesRequest](#fluxibri-orchestrator-ListNodesRequest) | [ListNodesReply](#fluxibri-orchestrator-ListNodesReply) |  |
| Heartbeat | [NodeHeartbeatRequest](#fluxibri-orchestrator-NodeHeartbeatRequest) | [NodeHeartbeatReply](#fluxibri-orchestrator-NodeHeartbeatReply) |  |
| ActiveSince | [ActiveSinceRequest](#fluxibri-orchestrator-ActiveSinceRequest) | [ListNodesReply](#fluxibri-orchestrator-ListNodesReply) |  |
| UpdateHardwareInfo | [UpdateHardwareInfoRequest](#fluxibri-orchestrator-UpdateHardwareInfoRequest) | [NodeHeartbeatReply](#fluxibri-orchestrator-NodeHeartbeatReply) |  |
| GetHardwareInfo | [GetHardwareInfoRequest](#fluxibri-orchestrator-GetHardwareInfoRequest) | [HardwareInfo](#fluxibri-orchestrator-HardwareInfo) |  |
| ListHardwareInfo | [ListHardwareInfoRequest](#fluxibri-orchestrator-ListHardwareInfoRequest) | [ListHardwareInfoReply](#fluxibri-orchestrator-ListHardwareInfoReply) |  |
| DeleteNode | [DeleteNodeRequest](#fluxibri-orchestrator-DeleteNodeRequest) | [DeleteNodeReply](#fluxibri-orchestrator-DeleteNodeReply) |  |


<a name="fluxibri-orchestrator-Orchestrator"></a>

### Orchestrator
Orchestrator service definition

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Ask | [QueryRequest](#fluxibri-orchestrator-QueryRequest) | [QueryResponse](#fluxibri-orchestrator-QueryResponse) |  |


<a name="fluxibri-orchestrator-Retriever"></a>

### Retriever
Retriever service definition for internal use

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| Retrieve | [RetrievalRequest](#fluxibri-orchestrator-RetrievalRequest) | [RetrievalResponse](#fluxibri-orchestrator-RetrievalResponse) |  |

 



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
