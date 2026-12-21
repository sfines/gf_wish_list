# wishlist-items Specification

## Purpose

Keep wishlist item previews legible and accessible when images are available, missing, or fail to load.

## Requirements

### Requirement: Item Image Display
The system SHALL display the item's selected image from `image_url` when it is available and loads successfully.

#### Scenario: Item image loads successfully
- **WHEN** the image at the item's `image_url` loads successfully
- **THEN** the item SHALL display the image in a 100 × 100 pixel preview
- **AND** the image SHALL cover the preview while preserving its aspect ratio

#### Scenario: Item has no image URL
- **WHEN** the item has no `image_url`
- **THEN** the item SHALL display a “No Image” placeholder instead of an image element
- **AND** the rest of the item details SHALL remain visible as applicable

### Requirement: Item Image Error Handling
The system SHALL replace a failed item image with the same placeholder used for items without an image URL.

#### Scenario: Image fails to load
- **WHEN** the image at the item's `image_url` fails to load
- **THEN** the failed image element SHALL be replaced by a “No Image” placeholder
- **AND** the rest of the item details SHALL remain visible as applicable
- **AND** the failure SHALL be logged to the browser console

### Requirement: Item Image Accessibility
The system SHALL provide alternative text for a rendered item image.

#### Scenario: Image has appropriate alt text
- **WHEN** an item image is rendered
- **THEN** its alternative text SHALL be the item title when present
- **AND** its alternative text SHALL be "Item preview" when the title is absent
