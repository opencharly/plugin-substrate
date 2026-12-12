// #VolumeValue is the host-side value gate def for the `volume` kind: the contract's volume node
// plus its description. @go(-): the body is read through spec.VolumeFields.
#VolumeValue: {schema.#VolumeFields, description?: string} @go(-)
