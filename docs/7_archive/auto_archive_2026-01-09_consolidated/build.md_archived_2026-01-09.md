---
title: "Protocol Documentation"
updated: 2026-01-09
---

# Protocol Documentation
<a name="top"></a>

# # Table of Contents

- [fluxibri/buildcoordinator/build.proto](#fluxibri_buildcoordinator_build-proto)
    - [GetStatusReply](#fluxibri-buildcoordinator-GetStatusReply)
    - [GetStatusRequest](#fluxibri-buildcoordinator-GetStatusRequest)
    - [SubmitBuildReply](#fluxibri-buildcoordinator-SubmitBuildReply)
    - [SubmitBuildRequest](#fluxibri-buildcoordinator-SubmitBuildRequest)

    - [BuildCoordinator](#fluxibri-buildcoordinator-BuildCoordinator)

- [Scalar Value Types](#scalar-value-types)

<a name="fluxibri_buildcoordinator_build-proto"></a>
<p align="right"><a href="#top">Top</a></p>

# # fluxibri/buildcoordinator/build.proto

<a name="fluxibri-buildcoordinator-GetStatusReply"></a>

# ## GetStatusReply

| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |
| state | [string](#string) |  | queued|running|succeeded|failed |
| error | [string](#string) |  |  |
| started | [int64](#int64) |  |  |
| ended | [int64](#int64) |  |  |
<a name="fluxibri-buildcoordinator-GetStatusRequest"></a>

# ## GetStatusRequest

| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |
<a name="fluxibri-buildcoordinator-SubmitBuildReply"></a>

# ## SubmitBuildReply

| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| id | [string](#string) |  |  |
<a name="fluxibri-buildcoordinator-SubmitBuildRequest"></a>

# ## SubmitBuildRequest

| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| builder | [string](#string) |  |  |
| platform | [string](#string) |  | e.g., &#34;linux/amd64,linux/arm64&#34; |
| registry | [bool](#bool) |  |  |
| verbose | [bool](#bool) |  |  |
<a name="fluxibri-buildcoordinator-BuildCoordinator"></a>

# ## BuildCoordinator
| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| SubmitBuild | [SubmitBuildRequest](#fluxibri-buildcoordinator-SubmitBuildRequest) | [SubmitBuildReply](#fluxibri-buildcoordinator-SubmitBuildReply) |  |
| GetStatus | [GetStatusRequest](#fluxibri-buildcoordinator-GetStatusRequest) | [GetStatusReply](#fluxibri-buildcoordinator-GetStatusReply) |  |

# # Scalar Value Types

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

