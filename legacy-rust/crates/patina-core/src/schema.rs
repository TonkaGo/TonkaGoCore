//! Class definitions and object data validation (`ARCHITECTURE.md` §7).
//!
//! Classes are stored as JSON and parsed here; object data is validated
//! server-side against the class definition, never only in the browser.

use std::collections::{BTreeMap, BTreeSet};
use std::fmt;

use serde_json::{Map, Value};
use thiserror::Error;

/// Errors raised while parsing a class definition.
#[derive(Debug, Clone, PartialEq, Eq, Error)]
pub enum SchemaError {
    #[error("class definition must be a JSON object")]
    NotAnObject,

    #[error("invalid class name: {0}")]
    InvalidClassName(String),

    #[error("invalid field name: {0}")]
    InvalidFieldName(String),

    #[error("missing required property: {0}")]
    MissingProperty(&'static str),

    #[error("invalid property '{property}': {context}")]
    InvalidProperty { property: String, context: String },

    #[error("unknown property '{property}' in {context}")]
    UnknownProperty { property: String, context: String },

    #[error("unknown field type: {0}")]
    UnknownFieldType(String),

    #[error("duplicate field: {0}")]
    DuplicateField(String),

    #[error("field type {0} requires at least one option")]
    MissingOptions(&'static str),

    #[error("reserved field name: {0}")]
    ReservedFieldName(String),
}

/// Field types supported in v1 (`ARCHITECTURE.md` §7).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FieldType {
    Input,
    Textarea,
    Wysiwyg,
    Number,
    Checkbox,
    Date,
    Select,
    Multiselect,
    Asset,
    Assets,
    Relation,
    Relations,
}

impl FieldType {
    /// Parse a field type from its JSON name.
    pub fn parse(raw: &str) -> Result<Self, SchemaError> {
        Ok(match raw {
            "input" => Self::Input,
            "textarea" => Self::Textarea,
            "wysiwyg" => Self::Wysiwyg,
            "number" => Self::Number,
            "checkbox" => Self::Checkbox,
            "date" => Self::Date,
            "select" => Self::Select,
            "multiselect" => Self::Multiselect,
            "asset" => Self::Asset,
            "assets" => Self::Assets,
            "relation" => Self::Relation,
            "relations" => Self::Relations,
            other => return Err(SchemaError::UnknownFieldType(other.to_owned())),
        })
    }

    /// The JSON name of this field type.
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Input => "input",
            Self::Textarea => "textarea",
            Self::Wysiwyg => "wysiwyg",
            Self::Number => "number",
            Self::Checkbox => "checkbox",
            Self::Date => "date",
            Self::Select => "select",
            Self::Multiselect => "multiselect",
            Self::Asset => "asset",
            Self::Assets => "assets",
            Self::Relation => "relation",
            Self::Relations => "relations",
        }
    }
}

/// One field of a class definition.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct FieldDefinition {
    pub name: String,
    pub field_type: FieldType,
    pub required: bool,
    pub localized: bool,
    pub options: Vec<String>,
    /// Allowed classes for `relation`/`relations` (empty = any class).
    pub allowed_classes: Vec<String>,
    /// Allowed asset types for `asset`/`assets` (empty = any type).
    pub allowed: Vec<String>,
}

/// A parsed class definition (`ARCHITECTURE.md` §7).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ClassDefinition {
    pub name: String,
    pub fields: Vec<FieldDefinition>,
}

/// Field names that collide with columns of the `objects` table and are
/// therefore rejected in class definitions.
const RESERVED_FIELD_NAMES: &[&str] = &[
    "id",
    "parent_id",
    "key",
    "path",
    "type",
    "class_id",
    "published",
    "data",
    "sort_index",
    "created_by",
    "created_at",
    "updated_at",
];

fn is_identifier(raw: &str) -> bool {
    let mut chars = raw.chars();
    match chars.next() {
        Some(c) if c.is_ascii_alphabetic() || c == '_' => {}
        _ => return false,
    }
    chars.all(|c| c.is_ascii_alphanumeric() || c == '_')
}

fn is_class_name(raw: &str) -> bool {
    is_identifier(raw) && raw.chars().next().is_some_and(|c| c.is_ascii_alphabetic())
}

fn is_iso_date(raw: &str) -> bool {
    let bytes = raw.as_bytes();
    if bytes.len() != 10 || bytes[4] != b'-' || bytes[7] != b'-' {
        return false;
    }
    let digits =
        |range: std::ops::Range<usize>| -> Option<u32> { raw.get(range)?.parse::<u32>().ok() };
    let (Some(year), Some(month), Some(day)) = (digits(0..4), digits(5..7), digits(8..10)) else {
        return false;
    };
    if !(1..=12).contains(&month) {
        return false;
    }
    let leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
    let days = match month {
        1 | 3 | 5 | 7 | 8 | 10 | 12 => 31,
        4 | 6 | 9 | 11 => 30,
        2 if leap => 29,
        2 => 28,
        _ => return false,
    };
    (1..=days).contains(&day)
}

fn invalid_property(property: &str, context: impl Into<String>) -> SchemaError {
    SchemaError::InvalidProperty {
        property: property.to_owned(),
        context: context.into(),
    }
}

fn parse_string_array(
    value: &Value,
    context: &str,
    property: &str,
) -> Result<Vec<String>, SchemaError> {
    let array = value
        .as_array()
        .ok_or_else(|| invalid_property(property, format!("{context} must be an array")))?;
    array
        .iter()
        .map(|item| {
            item.as_str().map(str::to_owned).ok_or_else(|| {
                invalid_property(property, format!("{context} entries must be strings"))
            })
        })
        .collect()
}

fn parse_bool(value: &Value, context: &str, property: &str) -> Result<bool, SchemaError> {
    value
        .as_bool()
        .ok_or_else(|| invalid_property(property, format!("{context} must be a boolean")))
}

fn ensure_known_keys(
    object: &Map<String, Value>,
    known: &[&str],
    context: &str,
) -> Result<(), SchemaError> {
    for key in object.keys() {
        if !known.contains(&key.as_str()) {
            return Err(SchemaError::UnknownProperty {
                property: key.clone(),
                context: context.to_owned(),
            });
        }
    }
    Ok(())
}

impl ClassDefinition {
    /// Parse a class definition from its JSON representation.
    pub fn parse(raw: &Value) -> Result<Self, SchemaError> {
        let object = raw.as_object().ok_or(SchemaError::NotAnObject)?;
        ensure_known_keys(object, &["name", "fields"], "class definition")?;

        let name = match object.get("name") {
            Some(value) => {
                let name = value.as_str().ok_or(SchemaError::NotAnObject)?;
                if !is_class_name(name) {
                    return Err(SchemaError::InvalidClassName(name.to_owned()));
                }
                name.to_owned()
            }
            None => String::new(),
        };

        let fields_value = object
            .get("fields")
            .ok_or(SchemaError::MissingProperty("fields"))?;
        let entries = fields_value
            .as_array()
            .ok_or_else(|| invalid_property("fields", "must be an array"))?;

        let mut fields = Vec::with_capacity(entries.len());
        let mut seen = BTreeSet::new();
        for (index, entry) in entries.iter().enumerate() {
            let field = Self::parse_field(entry, index)?;
            if !seen.insert(field.name.clone()) {
                return Err(SchemaError::DuplicateField(field.name));
            }
            fields.push(field);
        }

        Ok(Self { name, fields })
    }

    fn parse_field(raw: &Value, index: usize) -> Result<FieldDefinition, SchemaError> {
        let context = format!("field #{index}");
        let object = raw.as_object().ok_or(SchemaError::NotAnObject)?;
        ensure_known_keys(
            object,
            &[
                "name",
                "type",
                "required",
                "localized",
                "options",
                "allowed_classes",
                "allowed",
            ],
            &context,
        )?;

        let name = object
            .get("name")
            .and_then(Value::as_str)
            .ok_or(SchemaError::MissingProperty("name"))?;
        if !is_identifier(name) {
            return Err(SchemaError::InvalidFieldName(name.to_owned()));
        }
        if RESERVED_FIELD_NAMES.contains(&name) {
            return Err(SchemaError::ReservedFieldName(name.to_owned()));
        }

        let type_name = object
            .get("type")
            .and_then(Value::as_str)
            .ok_or(SchemaError::MissingProperty("type"))?;
        let field_type = FieldType::parse(type_name)?;

        let required = match object.get("required") {
            Some(value) => parse_bool(value, &context, "required")?,
            None => false,
        };
        let localized = match object.get("localized") {
            Some(value) => parse_bool(value, &context, "localized")?,
            None => false,
        };
        let options = match object.get("options") {
            Some(value) => parse_string_array(value, &context, "options")?,
            None => Vec::new(),
        };
        let allowed_classes = match object.get("allowed_classes") {
            Some(value) => parse_string_array(value, &context, "allowed_classes")?,
            None => Vec::new(),
        };
        let allowed = match object.get("allowed") {
            Some(value) => parse_string_array(value, &context, "allowed")?,
            None => Vec::new(),
        };

        if matches!(field_type, FieldType::Select | FieldType::Multiselect) && options.is_empty() {
            return Err(SchemaError::MissingOptions(field_type.as_str()));
        }

        Ok(FieldDefinition {
            name: name.to_owned(),
            field_type,
            required,
            localized,
            options,
            allowed_classes,
            allowed,
        })
    }

    /// Look up a field by name.
    pub fn field(&self, name: &str) -> Option<&FieldDefinition> {
        self.fields.iter().find(|field| field.name == name)
    }

    /// Names of all fields, in definition order.
    pub fn field_names(&self) -> impl Iterator<Item = &str> {
        self.fields.iter().map(|field| field.name.as_str())
    }
}

/// Field-level validation errors, keyed by field name
/// (`ARCHITECTURE.md` §14 error format).
#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct ValidationErrors {
    fields: BTreeMap<String, Vec<String>>,
}

impl ValidationErrors {
    /// Record an error code for a field.
    pub fn push(&mut self, field: &str, code: &str) {
        self.fields
            .entry(field.to_owned())
            .or_default()
            .push(code.to_owned());
    }

    /// Whether no errors were recorded.
    pub fn is_empty(&self) -> bool {
        self.fields.is_empty()
    }

    /// The error map as sent in API responses.
    pub fn into_fields(self) -> BTreeMap<String, Vec<String>> {
        self.fields
    }
}

impl fmt::Display for ValidationErrors {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        let parts: Vec<String> = self
            .fields
            .iter()
            .map(|(field, codes)| format!("{field}: {}", codes.join(", ")))
            .collect();
        write!(formatter, "{}", parts.join("; "))
    }
}

fn is_empty_value(value: &Value) -> bool {
    match value {
        Value::String(text) => text.is_empty(),
        Value::Array(items) => items.is_empty(),
        Value::Object(map) => map.is_empty(),
        Value::Bool(flag) => !flag,
        _ => false,
    }
}

fn validate_id(value: &Value) -> Result<Value, &'static str> {
    let id = match value {
        Value::Number(number) => number.as_i64(),
        Value::String(text) => text.trim().parse::<i64>().ok(),
        _ => None,
    };
    match id {
        Some(id) if id >= 1 => Ok(Value::Number(id.into())),
        _ => Err("type"),
    }
}

fn validate_scalar(field: &FieldDefinition, value: &Value) -> Result<Value, &'static str> {
    match field.field_type {
        FieldType::Input | FieldType::Textarea | FieldType::Wysiwyg => value
            .as_str()
            .map(|text| Value::String(text.to_owned()))
            .ok_or("type"),
        FieldType::Number => match value {
            Value::Number(_) => Ok(value.clone()),
            Value::String(text) => {
                if let Ok(integer) = text.trim().parse::<i64>() {
                    return Ok(Value::Number(integer.into()));
                }
                text.trim()
                    .parse::<f64>()
                    .ok()
                    .and_then(serde_json::Number::from_f64)
                    .map(Value::Number)
                    .ok_or("type")
            }
            _ => Err("type"),
        },
        FieldType::Checkbox => match value {
            Value::Bool(flag) => Ok(Value::Bool(*flag)),
            Value::String(text) => match text.trim().to_ascii_lowercase().as_str() {
                "true" | "on" | "1" => Ok(Value::Bool(true)),
                "false" | "0" | "" => Ok(Value::Bool(false)),
                _ => Err("type"),
            },
            _ => Err("type"),
        },
        FieldType::Date => match value {
            Value::String(text) if is_iso_date(text) => Ok(Value::String(text.clone())),
            _ => Err("type"),
        },
        FieldType::Select => {
            let text = value.as_str().ok_or("type")?;
            if field.options.iter().any(|option| option == text) {
                Ok(Value::String(text.to_owned()))
            } else {
                Err("option")
            }
        }
        FieldType::Multiselect => {
            let items: Vec<Value> = match value {
                Value::String(text) => vec![Value::String(text.clone())],
                Value::Array(items) => items.clone(),
                _ => return Err("type"),
            };
            let mut normalized = Vec::with_capacity(items.len());
            for item in items {
                let text = item.as_str().ok_or("type")?;
                if !field.options.iter().any(|option| option == text) {
                    return Err("option");
                }
                normalized.push(Value::String(text.to_owned()));
            }
            Ok(Value::Array(normalized))
        }
        FieldType::Asset | FieldType::Relation => validate_id(value),
        FieldType::Assets | FieldType::Relations => {
            let items = value.as_array().ok_or("type")?;
            items.iter().map(validate_id).collect()
        }
    }
}

/// Validate object data against a class definition and return the normalized
/// value to store (`ARCHITECTURE.md` §7).
///
/// `languages` restricts the accepted keys of localized fields; an empty slice
/// accepts any language key.
pub fn validate_object_data(
    definition: &ClassDefinition,
    data: &Value,
    languages: &[String],
) -> Result<Value, ValidationErrors> {
    let mut errors = ValidationErrors::default();

    let Some(source) = data.as_object() else {
        errors.push("$", "type");
        return Err(errors);
    };

    for key in source.keys() {
        if definition.field(key).is_none() {
            errors.push(key, "unknown_field");
        }
    }

    let mut normalized = Map::new();
    for field in &definition.fields {
        let Some(raw) = source.get(&field.name).filter(|value| !value.is_null()) else {
            if field.required {
                errors.push(&field.name, "required");
            }
            continue;
        };

        if field.localized {
            let Some(languages_map) = raw.as_object() else {
                errors.push(&field.name, "type");
                continue;
            };
            let mut language_values = Map::new();
            let mut has_value = false;
            for (language, value) in languages_map {
                if !languages.is_empty() && !languages.iter().any(|item| item == language) {
                    errors.push(&field.name, "unknown_language");
                    continue;
                }
                if value.is_null() {
                    continue;
                }
                match validate_scalar(field, value) {
                    Ok(normalized_value) => {
                        if !is_empty_value(&normalized_value) {
                            has_value = true;
                        }
                        language_values.insert(language.clone(), normalized_value);
                    }
                    Err(code) => errors.push(&field.name, code),
                }
            }
            if !language_values.is_empty() {
                if field.required && !has_value {
                    errors.push(&field.name, "required");
                } else {
                    normalized.insert(field.name.clone(), Value::Object(language_values));
                }
            } else if field.required {
                errors.push(&field.name, "required");
            }
            continue;
        }

        match validate_scalar(field, raw) {
            Ok(normalized_value) => {
                if field.required && is_empty_value(&normalized_value) {
                    errors.push(&field.name, "required");
                } else {
                    normalized.insert(field.name.clone(), normalized_value);
                }
            }
            Err(code) => errors.push(&field.name, code),
        }
    }

    if errors.is_empty() {
        Ok(Value::Object(normalized))
    } else {
        Err(errors)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn news_definition() -> ClassDefinition {
        ClassDefinition::parse(&json!({
            "name": "NewsArticle",
            "fields": [
                { "name": "title", "type": "input", "required": true, "localized": true },
                { "name": "teaser", "type": "textarea", "localized": true },
                { "name": "body", "type": "wysiwyg", "localized": true },
                { "name": "date", "type": "date", "required": true },
                { "name": "image", "type": "asset", "allowed": ["image"] },
                { "name": "related", "type": "relations", "allowed_classes": ["NewsArticle"] },
                { "name": "category", "type": "select", "options": ["Allgemein", "Technik"] }
            ]
        }))
        .expect("definition is valid")
    }

    #[test]
    fn parses_the_architecture_example() {
        let definition = news_definition();
        assert_eq!(definition.name, "NewsArticle");
        assert_eq!(definition.fields.len(), 7);
        assert!(definition.field("title").unwrap().required);
        assert!(definition.field("title").unwrap().localized);
        assert_eq!(
            definition.field("category").unwrap().field_type,
            FieldType::Select
        );
        assert_eq!(
            definition.field("date").unwrap().field_type,
            FieldType::Date
        );
    }

    #[test]
    fn name_is_optional_in_json() {
        let definition = ClassDefinition::parse(&json!({
            "fields": [ { "name": "title", "type": "input" } ]
        }))
        .expect("name is optional");
        assert_eq!(definition.name, "");
    }

    #[test]
    fn rejects_unknown_field_type() {
        let error = ClassDefinition::parse(&json!({
            "fields": [ { "name": "title", "type": "markdown" } ]
        }))
        .expect_err("unknown type");
        assert_eq!(error, SchemaError::UnknownFieldType("markdown".to_owned()));
    }

    #[test]
    fn rejects_duplicate_field() {
        let error = ClassDefinition::parse(&json!({
            "fields": [
                { "name": "title", "type": "input" },
                { "name": "title", "type": "textarea" }
            ]
        }))
        .expect_err("duplicate");
        assert_eq!(error, SchemaError::DuplicateField("title".to_owned()));
    }

    #[test]
    fn rejects_reserved_field_name() {
        let error = ClassDefinition::parse(&json!({
            "fields": [ { "name": "path", "type": "input" } ]
        }))
        .expect_err("reserved");
        assert_eq!(error, SchemaError::ReservedFieldName("path".to_owned()));
    }

    #[test]
    fn rejects_invalid_field_name() {
        let error = ClassDefinition::parse(&json!({
            "fields": [ { "name": "my title", "type": "input" } ]
        }))
        .expect_err("invalid name");
        assert_eq!(error, SchemaError::InvalidFieldName("my title".to_owned()));
    }

    #[test]
    fn rejects_select_without_options() {
        let error = ClassDefinition::parse(&json!({
            "fields": [ { "name": "category", "type": "select" } ]
        }))
        .expect_err("options required");
        assert_eq!(error, SchemaError::MissingOptions("select"));
    }

    #[test]
    fn rejects_unknown_property() {
        let error = ClassDefinition::parse(&json!({
            "fields": [ { "name": "title", "type": "input", "requird": true } ]
        }))
        .expect_err("typo");
        assert!(matches!(error, SchemaError::UnknownProperty { .. }));
    }

    #[test]
    fn validates_and_normalizes_object_data() {
        let definition = news_definition();
        let data = json!({
            "title": { "de": "Hallo", "en": "Hello" },
            "date": "2026-12-03",
            "category": "Technik",
            "image": "12",
            "related": [1, "2"],
            "teaser": { "de": "Kurz" }
        });

        let normalized = validate_object_data(&definition, &data, &[]).expect("valid");
        assert_eq!(normalized["title"]["de"], json!("Hallo"));
        assert_eq!(normalized["date"], json!("2026-12-03"));
        assert_eq!(normalized["category"], json!("Technik"));
        assert_eq!(normalized["image"], json!(12));
        assert_eq!(normalized["related"], json!([1, 2]));
        assert!(normalized.get("body").is_none());
    }

    #[test]
    fn rejects_missing_required_fields() {
        let definition = news_definition();
        let error =
            validate_object_data(&definition, &json!({ "teaser": "x" }), &[]).expect_err("fails");
        let fields = error.into_fields();
        assert_eq!(fields["date"], vec!["required".to_owned()]);
        assert_eq!(fields["title"], vec!["required".to_owned()]);
    }

    #[test]
    fn rejects_unknown_and_invalid_values() {
        let definition = news_definition();
        let data = json!({
            "title": { "de": "Hallo" },
            "date": "not-a-date",
            "category": "Unbekannt",
            "colour": "red"
        });
        let error = validate_object_data(&definition, &data, &[]).expect_err("fails");
        let fields = error.into_fields();
        assert_eq!(fields["date"], vec!["type".to_owned()]);
        assert_eq!(fields["category"], vec!["option".to_owned()]);
        assert_eq!(fields["colour"], vec!["unknown_field".to_owned()]);
        assert!(!fields.contains_key("title"));
    }

    #[test]
    fn enforces_language_allowlist() {
        let definition = news_definition();
        let data = json!({ "title": { "de": "Hallo", "fr": "Bonjour" }, "date": "2026-12-03" });
        let languages = vec!["de".to_owned(), "en".to_owned()];
        let error = validate_object_data(&definition, &data, &languages).expect_err("fails");
        assert_eq!(
            error.into_fields()["title"],
            vec!["unknown_language".to_owned()]
        );
    }

    #[test]
    fn required_localized_field_needs_a_value() {
        let definition = news_definition();
        let data = json!({ "title": { "de": "" }, "date": "2026-12-03" });
        let error = validate_object_data(&definition, &data, &[]).expect_err("fails");
        assert_eq!(error.into_fields()["title"], vec!["required".to_owned()]);
    }

    #[test]
    fn rejects_non_object_data() {
        let definition = news_definition();
        let error =
            validate_object_data(&definition, &json!("just a string"), &[]).expect_err("fails");
        assert_eq!(error.into_fields()["$"], vec!["type".to_owned()]);
    }

    #[test]
    fn checkbox_accepts_html_values() {
        let definition = ClassDefinition::parse(
            &json!({ "fields": [ { "name": "active", "type": "checkbox" } ] }),
        )
        .expect("valid");
        let data = json!({ "active": "on" });
        let normalized = validate_object_data(&definition, &data, &[]).expect("valid");
        assert_eq!(normalized["active"], json!(true));
    }

    #[test]
    fn rejects_invalid_dates() {
        assert!(is_iso_date("2026-12-03"));
        assert!(!is_iso_date("2026-02-31"));
        assert!(!is_iso_date("2026-02-29"));
        assert!(is_iso_date("2028-02-29"));
        assert!(!is_iso_date("26-12-03"));
    }
}
