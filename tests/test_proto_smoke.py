import logging
from llm_local import llm_local_pb2 as pb2
from google.protobuf.descriptor import FileDescriptor

def test_proto_descriptor():
    logging.debug("Proto-DESCRIPTOR type = %s", type(pb2.DESCRIPTOR))
    assert isinstance(pb2.DESCRIPTOR, FileDescriptor)
