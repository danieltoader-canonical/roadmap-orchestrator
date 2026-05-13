# Epic: Multi-Cloud Storage Support for Patching

## Team
Livepatch

## Title

**Add support for GCS and Azure blob store for patch storage**

## Why is this interesting?

This provides support for storing patch files in **Azure Blob Store**, **Google Cloud Storage**, **Oracle Cloud Infrastructure (OCI)** and **IBM Cloud** for customers using public clouds for on-prem deployments. It allows for a native cloud experience regardless of the provider, ensuring better integration with the customer's existing infrastructure.

## Business Value

* **Livepatch Deployment On-Prem on Public Cloud:** Enables seamless patching for enterprise customers who have standardized their operations on non-AWS platforms.
* **Optimized Performance:** Lower latency for patch downloads by keeping traffic within the same cloud ecosystem.
* **Cost Reduction:** Minimizes data egress charges by serving patches from the same provider/region as the client.

## Scope

Currently, the system supports AWS S3 and S3-compatible storage. This Epic involves:

1. **Extending the Storage Interface:** Abstracting the existing patch storage logic to support multiple cloud providers.
2. **Native Integration:** Adding specific implementations for:
* Google Cloud Storage (GCS)
* Azure Blob Storage
* Oracle Cloud Infrastructure (OCI) Object Storage
* IBM Storage


3. **Multi-Storage Upload:** Implementing a mechanism to upload patches to multiple configurable storage destinations simultaneously.

## Intelligent Content Delivery Logic

We aim to implement a "Proximity-First" delivery model. The system should detect the environment and location of the client to determine the optimal download source:

* **Cloud Provider Affinity:**
* If client is on **AWS** $\rightarrow$ Download from **S3**.
* If client is on **GCP** $\rightarrow$ Download from **GCS**.
* If client is on **Azure** $\rightarrow$ Download from **Azure Blob**.
* If client is on **IBM** $\rightarrow$ Download from **IBM**.


* **Geographic Routing:**
* If a machine is in the **USA**, it should route to a storage bucket located in a **USA region** to ensure maximum speed and compliance.



## Input Configuration

The system must allow administrators to define a list of target storages.
**Example Configuration:**

```yaml
storage_targets:
  - provider: aws
    bucket: patches-us-east-1
    region: us-east-1
  - provider: gcp
    bucket: patches-gcp-europe
    region: europe-west1
  - provider: azure
    container: livepatch-data
    account: storageacct1

```