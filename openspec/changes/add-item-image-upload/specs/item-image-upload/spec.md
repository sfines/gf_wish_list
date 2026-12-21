## ADDED Requirements

### Requirement: Owner uploads an image for an item without one

The system SHALL let the owner of a wishlist upload one image for an item in that wishlist when the item has no external `image_url`. The accepted formats are JPEG, PNG, WebP and GIF, decided by the file's actual content and not by its name or declared type alone. The system SHALL reject a file larger than 5 MiB, wider or taller than 8192 pixels, or not decodable as one of those formats, and SHALL store nothing for a rejected file.

#### Scenario: Owner uploads a valid image

- **WHEN** the owner uploads a 1 MiB JPEG for an item that has no `image_url`
- **THEN** the item shows that image and reports `image_uploaded` as true

#### Scenario: File over the size limit

- **WHEN** the owner uploads a file larger than 5 MiB
- **THEN** the system responds 413 and the item is unchanged

#### Scenario: Unsupported or disguised file

- **WHEN** the owner uploads an SVG, a text file renamed to `.jpg`, or an image whose declared type differs from its content
- **THEN** the system responds 415 or 422, stores nothing, and the item is unchanged

#### Scenario: Image dimensions too large

- **WHEN** the owner uploads an image more than 8192 pixels wide or tall
- **THEN** the system responds 422 and stores nothing

### Requirement: An item has one image source

The system SHALL keep an item's external `image_url` and its uploaded image mutually exclusive. An upload SHALL be refused while the item has an external `image_url`, and an external `image_url` SHALL be refused while the item has an uploaded image. Removing the uploaded image SHALL make the item imageless again.

#### Scenario: Upload to an item with an external image

- **WHEN** the owner uploads a file for an item whose `image_url` is set
- **THEN** the system responds 409 and the item is unchanged

#### Scenario: Selecting an external image over an upload

- **WHEN** the owner sets `image_url` on an item that has an uploaded image
- **THEN** the system responds 422, the item is unchanged, and the uploaded image remains

#### Scenario: Remove then select

- **WHEN** the owner removes the uploaded image and then sets an external `image_url`
- **THEN** the item shows the external image and reports `image_uploaded` as false

### Requirement: Only the wishlist owner can change an uploaded image

The system SHALL allow only the authenticated owner of the wishlist to upload, replace or remove an item's image. Requests from anyone else, including followers and visitors holding a share link, SHALL be refused before any file is written to storage.

#### Scenario: Signed-out request

- **WHEN** a request without a valid access token tries to upload an image
- **THEN** the system responds 401 and stores nothing

#### Scenario: Non-owner request

- **WHEN** a signed-in user who does not own the wishlist tries to upload or remove an image, even if they can view the wishlist
- **THEN** the system responds 403 or 404 and stores nothing

### Requirement: Uploaded images are private and shown through short-lived URLs

The system SHALL store uploaded images in a private object-storage bucket and SHALL NOT make the bucket or its objects publicly readable. The system SHALL return, as the item's `image_url`, a signed URL that expires after at most fifteen minutes, for every viewer who can read the item: the owner, followers, and visitors holding the share link. The system SHALL NOT expose the stored object path in any response, and SHALL NOT persist a signed URL in the database.

#### Scenario: Visitor sees an uploaded image

- **WHEN** a visitor opens a shared wishlist containing an item with an uploaded image
- **THEN** the item's `image_url` is a signed URL that loads the image and stops working after it expires

#### Scenario: Direct bucket access

- **WHEN** someone requests an uploaded object's plain bucket URL without a valid signature
- **THEN** storage denies the request

#### Scenario: Object path stays internal

- **WHEN** any item is read through the API
- **THEN** the response contains no `image_path` field

#### Scenario: Cross-item path is impossible

- **WHEN** any client tries to store an `image_path` that belongs to another item
- **THEN** the database rejects the write

### Requirement: Replacing and removing images cleans up storage

The system SHALL let the owner replace the uploaded image with a new upload, and remove it. The system SHALL delete a stored object at the time of a replace, a removal, or a deletion of its item or wishlist only when the item is claimed. A failed cleanup SHALL NOT fail the request that triggered it and SHALL be logged.

#### Scenario: Replace

- **WHEN** the owner uploads a new image for a claimed item that already has an uploaded image
- **THEN** the item shows the new image and the previous object is deleted

#### Scenario: Replace on an unclaimed item

- **WHEN** the owner uploads a new image for an unclaimed item that already has an uploaded image
- **THEN** the item shows the new image, the previous object is left for the sweeper, and nothing is deleted at request time

#### Scenario: Remove

- **WHEN** the owner removes the uploaded image from a claimed item
- **THEN** the item has no image, the response is 204, and the object is deleted

#### Scenario: Remove from an unclaimed item

- **WHEN** the owner removes the uploaded image from an unclaimed item
- **THEN** the item has no image, the response is 204, and the object is left for the sweeper



- **WHEN** the scheduled sweeper runs and finds a stored object that no item references and that is older than the grace period
- **THEN** the object is deleted and the deletion is logged

#### Scenario: Failed upload keeps the old image

- **WHEN** an upload fails after validation, for example because storage is unavailable
- **THEN** the item keeps its previous image and no orphan object remains from this attempt where cleanup is possible

### Requirement: Uploads degrade safely when storage is unavailable

The system SHALL answer 503 with a problem response when image storage is not configured, cannot be reached, or the service is at its limit of concurrent uploads, and SHALL leave every other wishlist and item operation working. The system SHALL NOT require a service account key file or any new secret to read or write images.

#### Scenario: Storage not configured

- **WHEN** the service runs without a configured bucket and a client uploads an image
- **THEN** the system responds 503 and all other endpoints behave as before

#### Scenario: Image URL cannot be signed

- **WHEN** signing an uploaded image's URL fails while reading a wishlist
- **THEN** the wishlist is still returned, that item's `image_url` is null, and the failure is logged

### Requirement: Owner can upload from the item dialog

The item dialog SHALL offer a file chooser for an image when the item has no image, show a preview of the chosen file before saving, check type and size in the browser before sending, and show the server's reason when an upload is rejected. When the item has an uploaded image, the dialog SHALL offer replace and remove. When the item has an external image, the dialog SHALL NOT offer an upload.

#### Scenario: Choose a file while adding an item

- **WHEN** the owner adds an item without a link, chooses a valid image, and saves
- **THEN** the item is created and the image is uploaded, and the item shows the image

#### Scenario: Oversized file chosen

- **WHEN** the owner chooses a file over 5 MiB
- **THEN** the dialog shows a size message and sends nothing

#### Scenario: Upload fails after the item is created

- **WHEN** the item is created but its upload fails
- **THEN** the item remains, the owner sees an error naming the cause, and can retry from the edit dialog

#### Scenario: Editing an item with an uploaded image

- **WHEN** the owner edits the title of an item that has an uploaded image and saves
- **THEN** the signed URL is not written back into `image_url` and the uploaded image remains

### Requirement: A scheduled sweeper removes unreferenced images

The system SHALL run a scheduled sweeper that deletes any stored object that no item references and that is older than a grace period, so that objects of unclaimed items are removed once no item uses them. The sweeper SHALL log each deletion and SHALL NOT delete an object that an item still references.

#### Scenario: Sweeper removes unreferenced objects

- **WHEN** the scheduled sweeper runs and finds a stored object that no item references and that is older than the grace period
- **THEN** the object is deleted and the deletion is logged

#### Scenario: Sweeper keeps referenced objects

- **WHEN** the scheduled sweeper runs and finds a stored object that an item still references
- **THEN** the object is kept
