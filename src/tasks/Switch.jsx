import React from 'react';
import './switch.css';

// <Switch checked onChange label hint? disabled? />: an on/off option, a check box drawn as a track and a knob and
// named a switch for screen readers. onChange(checked); hint is a line under the label.
export default function Switch({ checked, onChange, label, hint, disabled = false }) {
  return (
    <label className={'ts-switch' + (disabled ? ' disabled' : '')}>
      <input type="checkbox" role="switch" checked={checked} disabled={disabled}
        onChange={(event) => onChange(event.target.checked)} />
      <span className="ts-switch-text">
        <span>{label}</span>
        {hint && <span className="ts-switch-hint">{hint}</span>}
      </span>
    </label>
  );
}
