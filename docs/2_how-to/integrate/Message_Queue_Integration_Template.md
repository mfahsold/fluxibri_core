---
title: "Message Queue Integration Template"
summary: "Template for integrating message queues with applications on Fluxibri"
updated: 2026-01-20
---

# Message Queue Integration Template

This template shows how to configure your application to work with message queues (RabbitMQ, Kafka, NATS).

## RabbitMQ Example

### 1. Create RabbitMQ Credentials

```bash
kubectl create namespace my-project

kubectl create secret generic rabbitmq-credentials \
  --from-literal=username=myapp \
  --from-literal=password=secure-password \
  -n my-project
```

### 2. Create ConfigMap for Queue Configuration

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: rabbitmq-config
  namespace: my-project
data:
  rabbitmq-host: "rabbitmq.my-project.svc.cluster.local"
  rabbitmq-port: "5672"
  rabbitmq-management-port: "15672"
  # Application-specific queues/exchanges
  queue-name: "myapp-task-queue"
  exchange-name: "myapp-events"
```

Apply:
```bash
kubectl apply -f rabbitmq-config.yaml
```

### 3. Deployment with Message Queue

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-task-processor
  namespace: my-project
spec:
  replicas: 2
  selector:
    matchLabels:
      app: my-task-processor
  template:
    metadata:
      labels:
        app: my-task-processor
    spec:
      serviceAccountName: my-app
      containers:
      - name: processor
        image: registry.registry.svc.cluster.local:5000/my-task-processor:latest
        ports:
        - containerPort: 8080
        env:
        # RabbitMQ connection
        - name: RABBITMQ_HOST
          valueFrom:
            configMapKeyRef:
              name: rabbitmq-config
              key: rabbitmq-host
        - name: RABBITMQ_PORT
          valueFrom:
            configMapKeyRef:
              name: rabbitmq-config
              key: rabbitmq-port
        - name: RABBITMQ_USER
          valueFrom:
            secretKeyRef:
              name: rabbitmq-credentials
              key: username
        - name: RABBITMQ_PASSWORD
          valueFrom:
            secretKeyRef:
              name: rabbitmq-credentials
              key: password
        # Queue configuration
        - name: TASK_QUEUE_NAME
          valueFrom:
            configMapKeyRef:
              name: rabbitmq-config
              key: queue-name
        - name: EXCHANGE_NAME
          valueFrom:
            configMapKeyRef:
              name: rabbitmq-config
              key: exchange-name
        resources:
          requests:
            cpu: "100m"
            memory: "256Mi"
          limits:
            cpu: "500m"
            memory: "512Mi"
```

### 4. Python Client Example

```python
import pika
import os
import json

# Get connection details
rabbitmq_host = os.environ.get('RABBITMQ_HOST', 'localhost')
rabbitmq_port = int(os.environ.get('RABBITMQ_PORT', 5672))
rabbitmq_user = os.environ.get('RABBITMQ_USER', 'guest')
rabbitmq_password = os.environ.get('RABBITMQ_PASSWORD', 'guest')

# Create connection
credentials = pika.PlainCredentials(rabbitmq_user, rabbitmq_password)
connection = pika.BlockingConnection(
    pika.ConnectionParameters(
        host=rabbitmq_host,
        port=rabbitmq_port,
        credentials=credentials
    )
)
channel = connection.channel()

# Declare queue
queue_name = os.environ.get('TASK_QUEUE_NAME', 'default-queue')
channel.queue_declare(queue=queue_name, durable=True)

# Consume messages
def callback(ch, method, properties, body):
    try:
        message = json.loads(body)
        print(f"Processing: {message}")
        # Do work here
        ch.basic_ack(delivery_tag=method.delivery_tag)
    except Exception as e:
        print(f"Error: {e}")
        ch.basic_nack(delivery_tag=method.delivery_tag, requeue=True)

channel.basic_consume(queue=queue_name, on_message_callback=callback)
print("Waiting for messages...")
channel.start_consuming()
```

## Kafka Example

### 1. Create Kafka Credentials

```bash
kubectl create secret generic kafka-credentials \
  --from-literal=sasl-username=myapp \
  --from-literal=sasl-password=secure-password \
  -n my-project
```

### 2. Kafka Configuration

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: kafka-config
  namespace: my-project
data:
  kafka-brokers: "kafka-broker-1.my-project.svc.cluster.local:9092,kafka-broker-2.my-project.svc.cluster.local:9092"
  kafka-topic: "myapp-events"
  kafka-group-id: "myapp-consumer-group"
```

### 3. Python Kafka Producer

```python
from kafka import KafkaProducer
import json
import os

brokers = os.environ.get('KAFKA_BROKERS', 'localhost:9092').split(',')

producer = KafkaProducer(
    bootstrap_servers=brokers,
    sasl_mechanism='PLAIN',
    sasl_plain_username=os.environ.get('KAFKA_USER'),
    sasl_plain_password=os.environ.get('KAFKA_PASSWORD'),
    security_protocol='SASL_PLAINTEXT',
    value_serializer=lambda v: json.dumps(v).encode('utf-8')
)

# Send message
topic = os.environ.get('KAFKA_TOPIC', 'default')
message = {'event': 'user_signup', 'user_id': 123}
future = producer.send(topic, message)

# Wait for send
record_metadata = future.get(timeout=10)
print(f"Sent to {record_metadata.topic} partition {record_metadata.partition}")
```

### 4. Python Kafka Consumer

```python
from kafka import KafkaConsumer
import json
import os

brokers = os.environ.get('KAFKA_BROKERS', 'localhost:9092').split(',')
topic = os.environ.get('KAFKA_TOPIC', 'default')
group_id = os.environ.get('KAFKA_GROUP_ID', 'default-group')

consumer = KafkaConsumer(
    topic,
    bootstrap_servers=brokers,
    group_id=group_id,
    sasl_mechanism='PLAIN',
    sasl_plain_username=os.environ.get('KAFKA_USER'),
    sasl_plain_password=os.environ.get('KAFKA_PASSWORD'),
    security_protocol='SASL_PLAINTEXT',
    value_deserializer=lambda m: json.loads(m.decode('utf-8'))
)

for message in consumer:
    print(f"Received: {message.value}")
    # Process message
```

## NATS Example

### 1. NATS ConfigMap

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: nats-config
  namespace: my-project
data:
  nats-server: "nats://nats-server.my-project.svc.cluster.local:4222"
  nats-subject: "myapp.events"
```

### 2. Python NATS Client

```python
import asyncio
import nats
import os
import json

async def main():
    # Connect to NATS
    nc = await nats.connect(
        os.environ.get('NATS_SERVER', 'nats://localhost:4222')
    )

    # Subscribe to subject
    subject = os.environ.get('NATS_SUBJECT', 'myapp.events')

    async def message_handler(msg):
        data = json.loads(msg.data.decode())
        print(f"Received: {data}")

    sub = await nc.subscribe(subject, cb=message_handler)

    # Publish message
    await nc.publish(subject, json.dumps({'event': 'test'}).encode())

    # Keep running
    await asyncio.sleep(10)

    await nc.close()

asyncio.run(main())
```

## Common Message Queue Patterns

### Producer (Sends Messages)

```python
# Pseudo-code pattern
connection = connect_to_queue_service()
producer = connection.get_producer()

for event in events:
    producer.send(queue_name, event)
    print(f"Sent: {event}")
```

### Consumer (Processes Messages)

```python
# Pseudo-code pattern
connection = connect_to_queue_service()
consumer = connection.get_consumer(queue_name)

for message in consumer:
    try:
        process_message(message)
        consumer.acknowledge(message)  # Mark as done
    except Exception as e:
        consumer.nack(message, requeue=True)  # Retry later
```

### Worker Pool

Deploy multiple consumer replicas to process messages in parallel:

```yaml
kind: Deployment
spec:
  replicas: 3  # 3 workers processing in parallel
  template:
    metadata:
      labels:
        app: message-consumer
    spec:
      containers:
      - name: worker
        image: my-consumer:latest
        env:
        - name: KAFKA_GROUP_ID
          value: myapp-consumers  # All workers share same group
```

## Testing Message Queue

### Port-Forward to Message Queue

```bash
# For RabbitMQ management UI
kubectl port-forward svc/rabbitmq 15672:15672 -n my-project
# Access: http://localhost:15672

# For direct connection testing
kubectl port-forward svc/rabbitmq 5672:5672 -n my-project
```

### Test from Pod

```bash
# Enter a pod
kubectl exec -it deployment/my-task-processor -n my-project -- /bin/bash

# Test connectivity
python3 -c "
import pika
creds = pika.PlainCredentials('$RABBITMQ_USER', '$RABBITMQ_PASSWORD')
conn = pika.BlockingConnection(
    pika.ConnectionParameters(host='$RABBITMQ_HOST', credentials=creds)
)
print('✅ Connected to RabbitMQ')
"
```

## RBAC for Message Queue Access

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: my-app-role
  namespace: my-project
rules:
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get"]
  resourceNames: ["rabbitmq-credentials", "kafka-credentials"]
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get"]
  resourceNames: ["rabbitmq-config", "kafka-config", "nats-config"]
```

## Troubleshooting

### Can't Connect to Message Queue

```bash
# Check if service exists
kubectl get svc -n my-project | grep rabbitmq

# Check if pods are running
kubectl get pods -n my-project -l app=rabbitmq

# Test from pod
kubectl exec -it deployment/my-app -n my-project -- \
  nc -zv rabbitmq.my-project.svc.cluster.local 5672

# Check credentials
kubectl get secret rabbitmq-credentials -n my-project -o yaml
```

### Messages Not Being Processed

```bash
# Check consumer logs
kubectl logs -f deployment/my-consumer -n my-project

# Check message queue depth
# Access RabbitMQ management: http://localhost:15672
# Or via CLI:
kubectl exec -it svc/rabbitmq -n my-project -- \
  rabbitmqctl list_queues name messages consumers
```

### Authentication Failed

```bash
# Verify credentials
kubectl get secret <secret-name> -n my-project -o yaml

# Check if environment variables set
kubectl exec -it pod/<pod> -n my-project -- env | grep RABBITMQ_

# Re-create secret with correct credentials
kubectl delete secret rabbitmq-credentials -n my-project
kubectl create secret generic rabbitmq-credentials \
  --from-literal=username=correct_user \
  --from-literal=password=correct_password \
  -n my-project
```

## See Also

- [Database Integration Template](./Database_Integration_Template.md)
- [Multi-Tenant Isolation](../secure/Multi_Tenant_Isolation.md)
- [RBAC Configuration Guide](../ops/RBAC_Configuration_Guide.md)
