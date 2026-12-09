package options

type GetOperationOptions struct {
	*Options
}

func (o *GetOperationOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

type ListOperationsOptions struct {
	*Options
	PageSize     *int
	PageToken    *string
	Status       *string
	ResourceType *string
}

func (o *ListOperationsOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

func (o *ListOperationsOptions) GetPageSize() *int {
	if o != nil && o.PageSize != nil {
		return o.PageSize
	}

	return nil
}

func (o *ListOperationsOptions) GetPageToken() *string {
	if o != nil && o.PageToken != nil {
		return o.PageToken
	}

	return nil
}

func (o *ListOperationsOptions) GetStatus() *string {
	if o != nil && o.Status != nil {
		return o.Status
	}

	return nil
}

func (o *ListOperationsOptions) GetResourceType() *string {
	if o != nil && o.ResourceType != nil {
		return o.ResourceType
	}

	return nil
}
