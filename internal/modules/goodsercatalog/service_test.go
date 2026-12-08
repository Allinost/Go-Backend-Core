package goodsercatalog

import "testing"

func TestCatalogObjectKey(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "signed rustfs url",
			url:  "https://rfs.example.com/go-backend-core/goodser/catalogs/abc.jpg?X-Amz-Signature=1",
			want: "goodser/catalogs/abc.jpg",
		},
		{
			name: "plain url",
			url:  "https://cdn.example.com/goodser/catalogs/def.png",
			want: "goodser/catalogs/def.png",
		},
		{
			name: "external url",
			url:  "https://example.com/images/abc.jpg",
			want: "",
		},
		{
			name: "invalid url",
			url:  "://bad",
			want: "",
		},
		{
			name: "empty url",
			url:  "  ",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := catalogObjectKey(tt.url); got != tt.want {
				t.Fatalf("catalogObjectKey(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}
